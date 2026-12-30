#!/usr/bin/env python3
"""检查 go.mod 中的依赖是否命中 GitHub 仓库级 Security Advisories。

为什么需要这个脚本：
  部分漏洞（例如 GHSA-rr88-2jvc-fqwm）只发布在依赖仓库的 Security Advisories 页面，
  没有进入 GitHub 全局 Advisory Database / OSV，因此 govulncheck、Dependabot、Snyk
  都扫不到。本脚本直接拉取各仓库的 /security-advisories API 并与 go.mod 版本比对，
  另外附带两项核对：
    1. cosmos/security 仓库 ADVISORIES.md 的 ASA 公告索引（检查是否有没扫到的仓库）
    2. docs.cosmos.network release-family 的官方支持矩阵（supported / security only / EOL）

扫描范围（--scope）：
  all     go.mod 全部依赖（默认）。GitHub 模块按 owner/repo 自动推断仓库，非 GitHub 模块
         走 SPECIAL_REPOS 显式映射（golang.org/x/*、google.golang.org/*、go.opentelemetry.io/*
         等）。被 replace 到其它仓库 fork 的模块会跳过并列在末尾；同仓库钉版本的
         （如 gin => gin v1.9.1）按生效版本照常比对。
  cosmos  只查 Cosmos 生态核心依赖（cosmos/evm、cosmos-sdk、ibc-go、cometbft、wasmd、
          wasmvm、iavl、relayer、go-ethereum）。

匹配口径：
  - 公告里的 Go package 名与 go.mod 模块路径「精确」比对，保留 /vN 主版本后缀
    （shamaton/msgpack/v2 不会命中只出现在 /v3 的公告）；个别仓库公告把 package 写成
    仓库短名（cometbft、cosmos-sdk、jose2go）时对无 /vN 的模块做一次回退匹配。
  - 版本比较支持伪版本（v0.0.0-<时间戳>-<hash>），按时间戳排在同数字段正式版之前；
    range 为 all 视为全部命中，为 main/unreleased 视为未发布分支不命中。开放式区间
    （只有 >=x 没有上界、公告把起始版本当区间写）再用 patched_versions 兜底，
    已达到修补版本的不算命中。
  - 本脚本只看模块路径一致的 package；子包级公告（package 比模块多一层路径）与
    仓库公告缺条的（如 pion/stun v2）由默认开启的 OSV querybatch 补齐。

用法：
  python3 scripts/check_security_advisories.py [--go-mod go.mod] [--scope all|cosmos]
                                               [--no-osv] [--repo owner/name ...]

退出码：0 = 没命中；1 = 命中；2 = 拉取失败（至少一个仓库）。
凭证：可选环境变量 GITHUB_TOKEN（只用于提高 API 限额，不打印；全量扫描 220+ 仓库建议带上）。
"""
from __future__ import annotations

import argparse
import json
import os
import re
import ssl
import sys
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from typing import Dict, List, Optional, Tuple

# repo -> 需要比对的模块名前缀（去掉 /vN 后的规范名）
REPO_MODULES: Dict[str, List[str]] = {
    "cosmos/evm": ["github.com/cosmos/evm"],
    "cosmos/cosmos-sdk": [
        "github.com/cosmos/cosmos-sdk",
        "cosmossdk.io/",
    ],
    # ibc-go 已迁到 LF Decentralized Trust，原 cosmos/ibc-go 是 301 重定向
    "lfdt-ibc/ibc-go": ["github.com/cosmos/ibc-go"],
    "cometbft/cometbft": ["github.com/cometbft/cometbft"],
    "CosmWasm/wasmd": ["github.com/CosmWasm/wasmd"],
    "CosmWasm/wasmvm": ["github.com/CosmWasm/wasmvm"],
    "cosmos/iavl": ["github.com/cosmos/iavl"],
    "cosmos/relayer": ["github.com/cosmos/relayer"],
    "ethereum/go-ethereum": ["github.com/ethereum/go-ethereum"],
}

REPO_OF_MODULE = {
    "github.com/cosmos/evm": "cosmos/evm",
    "github.com/cosmos/cosmos-sdk": "cosmos/cosmos-sdk",
    "cosmossdk.io/core": "cosmos/cosmos-sdk",
    "cosmossdk.io/store": "cosmos/cosmos-sdk",
    "cosmossdk.io/api": "cosmos/cosmos-sdk",
    "cosmossdk.io/collections": "cosmos/cosmos-sdk",
    "cosmossdk.io/orm": "cosmos/cosmos-sdk",
    "github.com/cosmos/ibc-go": "lfdt-ibc/ibc-go",
    "github.com/cometbft/cometbft": "cometbft/cometbft",
    "github.com/CosmWasm/wasmd": "CosmWasm/wasmd",
    "github.com/CosmWasm/wasmvm": "CosmWasm/wasmvm",
    "github.com/cosmos/iavl": "cosmos/iavl",
    "github.com/cosmos/relayer": "cosmos/relayer",
    "github.com/ethereum/go-ethereum": "ethereum/go-ethereum",
}

# 非 github.com 路径的模块 → GitHub 仓库映射（按最长前缀匹配；github.com/* 与 golang.org/x/* 有通用规则）
SPECIAL_REPOS: List[Tuple[str, str]] = [
    ("go.opentelemetry.io/otel", "open-telemetry/opentelemetry-go"),
    ("go.opentelemetry.io/contrib", "open-telemetry/opentelemetry-go-contrib"),
    ("go.opentelemetry.io/auto", "open-telemetry/opentelemetry-go-instrumentation"),
    ("google.golang.org/grpc", "grpc/grpc-go"),
    ("google.golang.org/protobuf", "protocolbuffers/protobuf-go"),
    ("google.golang.org/genproto", "googleapis/go-genproto"),
    ("google.golang.org/api", "googleapis/google-api-go-client"),
    ("cloud.google.com/go", "googleapis/google-cloud-go"),
    ("gopkg.in/yaml.v2", "go-yaml/yaml"),
    ("gopkg.in/yaml.v3", "go-yaml/yaml"),
    ("go.yaml.in/yaml", "yaml/go-yaml"),
    ("go.uber.org/zap", "uber-go/zap"),
    ("go.uber.org/multierr", "uber-go/multierr"),
    ("go.uber.org/mock", "uber-go/mock"),
    ("cel.dev/expr", "google/cel-go"),
    ("go.etcd.io/bbolt", "etcd-io/bbolt"),
    ("sigs.k8s.io/yaml", "kubernetes-sigs/yaml"),
    ("filippo.io/edwards25519", "FiloSottile/edwards25519"),
    ("go.opencensus.io", "census-instrumentation/opencensus-go"),
    ("nhooyr.io/websocket", "nhooyr/websocket"),
    ("rsc.io/qr", "rsc/qr"),
    ("gotest.tools/v3", "gotestyourself/gotest.tools"),
    ("pgregory.net/rapid", "flyingmutant/rapid"),
]


def repo_of_module(mod: str) -> Optional[str]:
    """模块路径 -> GitHub 仓库 owner/name；无法映射返回 None。"""
    for key in (mod, normalize_module(mod)):
        if key in REPO_OF_MODULE:
            return REPO_OF_MODULE[key]
    if mod.startswith("cosmossdk.io/") or normalize_module(mod).startswith("cosmossdk.io/"):
        return "cosmos/cosmos-sdk"
    base = normalize_module(mod)
    if base.startswith("github.com/"):
        parts = base.split("/")
        if len(parts) >= 3:
            return parts[1] + "/" + parts[2]
        return None
    if base.startswith("golang.org/x/"):
        return "golang/" + base.split("/")[2]
    for prefix, repo in SPECIAL_REPOS:
        if (
            mod == prefix
            or mod.startswith(prefix + "/")
            or base == prefix
            or base.startswith(prefix + "/")
        ):
            return repo
    return None


# 仓库公告里个别 package 写作仓库短名（cometbft、cosmos-sdk、jose2go），允许对无 /vN 模块回退匹配
BARE_PKG_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.-]*")


def pkg_matches_module(pkg_name: str, module: str) -> bool:
    """公告里的 Go package 名与 go.mod 模块路径是否对应。

    模块路径必须保留 /vN 后缀比对：github.com/shamaton/msgpack/v2 与 /v3 是两个独立模块，
    仓库级公告会同时给两个模块各写一条 vuln（也可能只写一个 major）。
    """
    p = (pkg_name or "").strip().rstrip("/")
    p = re.sub(r"^https?://github\.com/", "github.com/", p)
    if p == module:
        return True
    if BARE_PKG_RE.fullmatch(p) and not re.search(r"/v\d+$", module):
        return p.lower() == module.rsplit("/", 1)[-1].lower()
    return False


# 官方支持矩阵（docs release-family）里的组件名 -> 规范模块名
SUPPORTED_COMPONENTS = {
    "github.com/cosmos/cosmos-sdk": "Cosmos SDK",
    "github.com/cometbft/cometbft": "CometBFT",
    "github.com/cosmos/evm": "Cosmos EVM",
    "github.com/CosmWasm/wasmd": "CosmWasm (wasmd)",
    "github.com/cosmos/ibc-go": "IBC Go",
}

# 走 GitHub Contents API（raw.githubusercontent.com 在部分网络/代理环境会握手超时）
ASA_INDEX_FILE = ("cosmos/security", "ADVISORIES.md")
SUPPORTED_VERSIONS_FILE = ("cosmos/docs", "sdk/latest/release-family.mdx")


def normalize_module(name: str) -> str:
    """github.com/cosmos/ibc-go/v10 -> github.com/cosmos/ibc-go"""
    return re.sub(r"/v\d+$", "", name)


def parse_go_mod(path: str) -> Tuple[Dict[str, Tuple[str, bool]], Dict[str, Tuple[str, str]]]:
    """返回 ({模块路径: (实际版本, 是否被 replace)}, {模块路径: (replace 目标, 目标版本)})。

    模块路径保留 /vN 后缀（go.yaml.in/yaml/v2 与 /v3 会同时在 go.mod 里，不能折叠成同一 key）；
    与公告比对时再用 normalize_module 去后缀。
    """
    mods: Dict[str, Tuple[str, bool]] = {}
    replaces: Dict[str, Tuple[str, str]] = {}
    in_require = False
    in_replace = False
    with open(path, "r", encoding="utf-8") as f:
        for raw in f:
            line = raw.split("//", 1)[0].strip()
            if not line:
                continue
            if line.startswith("require ("):
                in_require = True
                continue
            if line.startswith("replace ("):
                in_replace = True
                continue
            if line == ")":
                in_require = False
                in_replace = False
                continue
            if line.startswith("require "):
                parts = line.split()
                if len(parts) >= 3:
                    mods[parts[1]] = (parts[2], False)
                continue
            if line.startswith("replace "):
                line = line[len("replace "):]
            if in_replace or "=>" in line:
                if "=>" in line:
                    left, right = [x.strip() for x in line.split("=>", 1)]
                    lparts = left.split()
                    rparts = right.split()
                    if lparts and rparts:
                        replaces[lparts[0]] = (
                            rparts[0],
                            rparts[1] if len(rparts) > 1 else "",
                        )
                continue
            if in_require:
                parts = line.split()
                if len(parts) >= 2:
                    mods[parts[0]] = (parts[1], False)

    # 应用 replace：版本被显式指定的用目标版本（同仓库降版/钉版也按真实生效版本扫）
    for old, (new, newv) in replaces.items():
        if old in mods:
            if newv:
                mods[old] = (newv, True)
            else:
                mods[old] = (mods[old][0], True)
    return mods, replaces


def http_get_json(url: str, token: Optional[str]) -> Tuple[int, Optional[list], Dict[str, str]]:
    ctx = ssl._create_unverified_context()
    req = urllib.request.Request(url)
    req.add_header("Accept", "application/vnd.github+json")
    req.add_header("User-Agent", "uptick-advisory-check")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=ctx)
    )
    try:
        with opener.open(req, timeout=20) as resp:
            data = json.loads(resp.read().decode("utf-8"))
            return resp.status, data, dict(resp.headers)
    except urllib.error.HTTPError as e:
        return e.code, None, dict(e.headers or {})
    except Exception as e:  # noqa: BLE001
        print(f"  ! request failed: {url}: {e}", file=sys.stderr)
        return 0, None, {}


def fetch_advisories(repo: str, token: Optional[str]) -> Tuple[List[dict], bool]:
    out: List[dict] = []
    url = f"https://api.github.com/repos/{repo}/security-advisories?per_page=100"
    ok = True
    while url:
        status, data, headers = http_get_json(url, token)
        if status != 200 or data is None:
            hint = ""
            if status in (403, 429):
                hint = "（未认证限额 60 次/小时，可 export GITHUB_TOKEN=$(gh auth token) 后重跑）"
            print(f"  ! {repo}: HTTP {status}{hint}", file=sys.stderr)
            ok = False
            break
        out.extend(data)
        link = headers.get("Link") or headers.get("link") or ""
        m = re.search(r'<([^>]+)>;\s*rel="next"', link)
        url = m.group(1) if m else ""
    return out, ok


def fetch_text(repo: str, path: str, token: Optional[str]) -> Optional[str]:
    """用 Contents API 取文件原文（Accept: application/vnd.github.raw）。"""
    url = f"https://api.github.com/repos/{repo}/contents/{path}?ref=main"
    ctx = ssl._create_unverified_context()
    req = urllib.request.Request(url)
    req.add_header("Accept", "application/vnd.github.raw")
    req.add_header("User-Agent", "uptick-advisory-check")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=ctx)
    )
    last_err: Optional[Exception] = None
    for attempt in range(2):
        try:
            with opener.open(req, timeout=20) as resp:
                return resp.read().decode("utf-8", "replace")
        except Exception as e:  # noqa: BLE001
            last_err = e
            time.sleep(1 + attempt)
    print(f"  ! request failed: {url}: {last_err}", file=sys.stderr)
    return None


def fetch_asa_index(token: Optional[str]) -> Optional[List[dict]]:
    """解析 cosmos/security 仓库 ADVISORIES.md 表格 -> [{asa, team, severity, title, ghsa}]。"""
    text = fetch_text(ASA_INDEX_FILE[0], ASA_INDEX_FILE[1], token)
    if text is None:
        return None
    rows: List[dict] = []
    for line in text.splitlines():
        s = line.strip()
        if not s.startswith("|") or "GHSA-" not in s:
            continue
        cells = [c.strip() for c in s.strip("|").split("|")]
        if len(cells) < 4:
            continue
        m = re.search(r"GHSA-[0-9a-z]{4}-[0-9a-z]{4}-[0-9a-z]{4}", s)
        if not m:
            continue
        asa = re.search(r"ASA-\d{4}-\d{3}", cells[0])
        rows.append(
            {
                "asa": asa.group(0) if asa else cells[0],
                "team": cells[1],
                "severity": cells[2],
                "title": cells[3],
                "ghsa": m.group(0),
            }
        )
    return rows


def fetch_supported_versions(token: Optional[str]) -> Optional[Dict[str, Dict[str, str]]]:
    """解析 docs release-family 的 Markdown 表格 -> {组件名: {列名小写: 单元格原文}}。"""
    text = fetch_text(SUPPORTED_VERSIONS_FILE[0], SUPPORTED_VERSIONS_FILE[1], token)
    if text is None:
        return None
    header: List[str] = []
    out: Dict[str, Dict[str, str]] = {}
    for line in text.splitlines():
        s = line.strip()
        if not s.startswith("|"):
            continue
        cells = [c.strip() for c in s.strip("|").split("|")]
        if not cells or set("".join(cells)) <= set("-: "):
            continue
        if len(cells) >= 2 and cells[0] == "Component" and cells[1] == "Supported":
            header = [c.lower() for c in cells]
            continue
        if not header:
            continue
        name_m = re.match(r"\[([^\]]+)\]", cells[0])
        name = name_m.group(1) if name_m else cells[0]
        row: Dict[str, str] = {}
        for i, col in enumerate(header[1:], start=1):
            row[col] = cells[i] if i < len(cells) else ""
        out[name] = row
    return out


def version_in_cell(version: str, cell: str) -> bool:
    """判断 version 是否落在支持表单元格里，单元格形如 '0.53.x' 或 '0.54.x, 0.60.x, 0.61.x'。"""
    if not cell.strip():
        return False
    ver = ver_tuple(version)
    for tok in cell.split(","):
        tok = tok.strip().rstrip("xX").rstrip(".")
        if not tok:
            continue
        t = ver_tuple(tok)
        if len(t) >= 3:
            if cmp_ver(ver, t) == 0:
                return True
        elif ver[: len(t)] == t:
            return True
    return False


def support_status(version: str, row: Dict[str, str]) -> str:
    for key, label in (
        ("supported", "supported"),
        ("security patches only", "security patches only"),
        ("no longer patched", "no longer patched"),
    ):
        if version_in_cell(version, row.get(key, "")):
            return label
    return "not listed"


PSEUDO_VERSION_RE = re.compile(r"^\d+(?:\.\d+)*-(?:0\.)?(\d{14})-[0-9a-f]{7,40}$")
# 版本 token：优先匹配伪版本（v0.0.0-20230605162241-28ee0ee714f3 / v1.1.2-0.2018...）
VER_TOKEN = r"v?(?:\d+(?:\.\d+)*-(?:0\.)?\d{14}-[0-9a-f]{7,40}|\d+(?:\.\d+)*)"


def ver_tuple(v: str) -> Tuple[int, ...]:
    """版本号转可比较 tuple。

    伪版本（v0.0.0-<yyyymmddhhmmss>-<hash>）在数字段后追加 (-1, 时间戳)：
    与同数字段的正式版比较时视为更小（semver prerelease），彼此之间按时间戳比较。
    """
    s = v.strip()
    if s[:1] in ("v", "V"):
        s = s[1:]
    m = re.match(r"(\d+(?:\.\d+)*)", s)
    if not m:
        return (0,)
    nums = tuple(int(x) for x in m.group(1).split("."))
    pm = PSEUDO_VERSION_RE.match(s)
    if pm:
        return nums + (-1, int(pm.group(1)))
    return nums


def cmp_ver(a: Tuple[int, ...], b: Tuple[int, ...]) -> int:
    n = max(len(a), len(b))
    aa = a + (0,) * (n - len(a))
    bb = b + (0,) * (n - len(b))
    return (aa > bb) - (aa < bb)


def parse_clause(clause: str) -> List[Tuple[str, Tuple[int, ...]]]:
    """把一段约束解析成 [(op, version)]，支持 '< 0.6.6'、'>= 0.51.0 < 0.55.1'、'0.60.0'。"""
    out: List[Tuple[str, Tuple[int, ...]]] = []
    pos = 0
    s = clause.strip()
    for m in re.finditer(r"(<=|>=|<|>|=)?\s*(" + VER_TOKEN + r")", s):
        gap = s[pos:m.start()]
        if gap.strip(" ,"):
            raise ValueError(f"cannot parse version range clause: {clause!r}")
        out.append((m.group(1) or "=", ver_tuple(m.group(2))))
        pos = m.end()
    if s[pos:].strip(" ,"):
        raise ValueError(f"cannot parse version range clause: {clause!r}")
    return out


def match_op(ver: Tuple[int, ...], op: str, target: Tuple[int, ...]) -> bool:
    c = cmp_ver(ver, target)
    return {
        "<": c < 0,
        "<=": c <= 0,
        ">": c > 0,
        ">=": c >= 0,
        "=": c == 0,
    }[op]


def range_match(version: str, rng: str, patched: str = "") -> bool:
    """判断版本是否落在公告区间内。区间写成散文时退化用 patched 版本推断。"""
    r = (rng or "").strip()
    if not r or r in ("*", ">= 0.0.0") or r.lower() == "all":
        return True
    if re.fullmatch(r"(main|master|head|dev|unreleased)", r, re.I):
        # GitHub 上用来标记「未发布分支」的区间，不对应任何已发布版本
        return False
    ver = ver_tuple(version)
    unparseable = False
    for clause in r.split("||"):
        try:
            conds = parse_clause(clause)
        except ValueError:
            unparseable = True
            break
        if conds and all(match_op(ver, op, target) for op, target in conds):
            return True
    if not unparseable:
        return False
    # 散文区间（如 '>= 0.38.x, unreleased v1.x, and main'）：按 patched 列表推断
    patched_vers = [ver_tuple(x) for x in re.findall(r"\d+(?:\.\d+)+", patched or "")]
    for pv in patched_vers:
        if len(pv) >= 2 and ver[:2] == pv[:2] and cmp_ver(ver, pv) >= 0:
            return False
    return True


def patched_covers(version: str, patched: str) -> bool:
    """patched_versions 里列出的阈值版本是否已覆盖当前版本（同 major.minor 比较）。

    用于开放式区间（公告只写 `>= v0.9.1` 而没给上界，修没修得看 patched 字段）。
    """
    ver = ver_tuple(version)
    for tok in (patched or "").split(","):
        t = re.sub(r"^(>=|>|=)\s*", "", tok.strip())
        if not t or not re.fullmatch(VER_TOKEN, t):
            continue
        pv = ver_tuple(t)
        if len(pv) >= 2 and ver[:2] == pv[:2] and cmp_ver(ver, pv) >= 0:
            return True
    return False


def advisory_matches_module(adv: dict, module: str, version: str) -> Optional[dict]:
    """module 必须是 go.mod 里的完整模块路径（保留 /vN 后缀）。"""
    for vuln in adv.get("vulnerabilities") or []:
        pkg = vuln.get("package") or {}
        if pkg.get("ecosystem") != "go":
            continue
        if not pkg_matches_module(pkg.get("name") or "", module):
            continue
        rng = vuln.get("vulnerable_version_range") or ""
        patched = vuln.get("patched_versions") or ""
        if not range_match(version, rng, patched):
            continue
        # 无上界的开放式区间：如果 patched 已给出覆盖当前版本的修补版本，不算命中
        if patched and "<" not in rng and patched_covers(version, patched):
            continue
        return {
            "range": rng,
            "patched": patched,
        }
    return None


OSV_BATCH_URL = "https://api.osv.dev/v1/querybatch"


def query_osv(entries: List[Tuple[str, str]]) -> Optional[Dict[str, List[dict]]]:
    """OSV querybatch 按 (module, version) 查版本级命中 -> {module@version: [vuln...]}。

    OSV 是按 Go package 建档并映射到模块的（子包级、未被代码调用的也会列出），
    能补上仓库级公告按「模块路径精确匹配」照不到的子包场景（例如 otel 的 baggage/propagation）。
    """
    out: Dict[str, List[dict]] = {}
    ctx = ssl._create_unverified_context()
    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=ctx)
    )
    for i in range(0, len(entries), 200):
        batch = entries[i : i + 200]
        payload = {
            "queries": [
                {"package": {"name": name, "ecosystem": "Go"}, "version": ver}
                for name, ver in batch
            ]
        }
        req = urllib.request.Request(OSV_BATCH_URL, data=json.dumps(payload).encode("utf-8"))
        req.add_header("Content-Type", "application/json")
        req.add_header("User-Agent", "uptick-advisory-check")
        resp_json = None
        last_err: Optional[Exception] = None
        for attempt in range(3):
            try:
                with opener.open(req, timeout=30) as resp:
                    resp_json = json.loads(resp.read().decode("utf-8"))
                break
            except Exception as e:  # noqa: BLE001
                last_err = e
                time.sleep(1 + attempt)
        if resp_json is None:
            print(f"  ! OSV request failed after 3 attempts: {last_err}", file=sys.stderr)
            return None
        for (name, ver), r in zip(batch, resp_json.get("results") or []):
            vulns = r.get("vulns") or []
            if vulns:
                out[f"{name}@{ver}"] = vulns
    return out


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--go-mod", default="go.mod")
    ap.add_argument("--repo", action="append", default=[], help="额外/指定 owner/name")
    ap.add_argument(
        "--scope",
        choices=("all", "cosmos"),
        default="all",
        help="all=go.mod 全部依赖（默认）；cosmos=只查 Cosmos 生态核心依赖",
    )
    ap.add_argument(
        "--osv",
        action=argparse.BooleanOptionalAction,
        default=True,
        help="用 OSV querybatch 做模块级版本比对（默认开启；--no-osv 关闭）",
    )
    args = ap.parse_args()

    token = os.environ.get("GITHUB_TOKEN") or None
    mods, replaces = parse_go_mod(args.go_mod)

    # 选出需要检查的模块
    watch: List[Tuple[str, str, bool, str]] = []  # (module, version, pinned_by_same_repo_replace, repo)
    pkg: List[Tuple[str, str]] = []  # 推断不出 GitHub 仓库的模块
    skipped: List[Tuple[str, str, str]] = []  # (module, version, replace target)
    for mod, (ver, replaced) in sorted(mods.items()):
        repo = repo_of_module(mod)
        if not repo:
            pkg.append((mod, ver))
            continue
        if args.scope == "cosmos" and repo not in REPO_MODULES:
            continue
        if replaced:
            tgt = replaces.get(mod)
            if tgt and repo_of_module(tgt[0]) == repo:
                # 同仓库降版/钉版（如 gin => gin v1.9.1）：按生效版本照常比对
                watch.append((mod, tgt[1] or ver, True, repo))
            else:
                skipped.append((mod, ver, tgt[0] if tgt else "local path"))
            continue
        watch.append((mod, ver, False, repo))

    repos = sorted({r for _, _, _, r in watch} | set(args.repo))
    print(
        f"go.mod: {args.go_mod}，scope={args.scope}，待查模块 {len(watch)} 个，"
        f"仓库 {len(repos)} 个"
        + (f"，无仓库映射 {len(pkg)} 个" if pkg else "")
    )
    cache: Dict[str, List[dict]] = {}
    any_fail = False
    with ThreadPoolExecutor(max_workers=6) as ex:
        futures = {repo: ex.submit(fetch_advisories, repo, token) for repo in repos}
        for repo in repos:
            advs, ok = futures[repo].result()
            cache[repo] = advs
            any_fail = any_fail or not ok
            if advs or not ok:
                print(f"  {repo}: {len(advs)} 条公告" + ("" if ok else " (拉取失败)"))
    quiet = sum(1 for r in repos if not cache[r])
    if quiet:
        print(f"  （其余 {quiet} 个仓库暂无已发布公告）")
    if pkg:
        print("  无法映射到 GitHub 仓库的模块（未检查）: " + ", ".join(m for m, _ in pkg))

    hits = 0
    hit_mods: List[Tuple[str, str]] = []
    for mod, ver, pinned, repo in watch:
        notes = []
        for adv in cache.get(repo, []):
            m = advisory_matches_module(adv, mod, ver)
            if not m:
                continue
            hits += 1
            notes.append((adv, m))
        if not notes:
            continue
        flag = " [pinned]" if pinned else ""
        print(f"\n[{mod} {ver}{flag}] {len(notes)} 条命中")
        hit_mods.append((mod, repo))
        for adv, m in sorted(notes, key=lambda x: (x[0].get("published_at") or ""), reverse=True):
            print(
                f"  - {adv.get('ghsa_id')} [{adv.get('severity')}] "
                f"range: {m['range']} patched: {m['patched']}"
            )
            print(f"    {adv.get('summary')}")
            print(f"    {(adv.get('html_url') or '')}  (published {adv.get('published_at')})")

    if skipped:
        print("\n已跳过 replace 到其它仓库（fork）的模块（上游公告不一定适用于 fork，需人工判断）:")
        for mod, ver, target in skipped:
            print(f"  - {mod} {ver}  =>  {target}")

    # ---- cosmos/security ASA 索引校验 ----
    asa = fetch_asa_index(token)
    if asa:
        fetched = {adv.get("ghsa_id") for advs in cache.values() for adv in advs}
        missing = [r for r in asa if r["ghsa"] not in fetched]
        teams = sorted({r["team"] for r in asa})
        print("\n== ASA 公告索引（cosmos/security ADVISORIES.md） ==")
        print(f"  共 {len(asa)} 条，覆盖团队: {', '.join(teams)}")
        if missing:
            print(f"  {len(missing)} 条 ASA 不在本次拉取的仓库公告中（可能属未扫描仓库或 API 未返回）:")
            for r in missing[:10]:
                print(f"    {r['asa']} {r['ghsa']} [{r['severity']}] {r['team']} - {r['title'][:70]}")
            if len(missing) > 10:
                print(f"    ... 其余 {len(missing) - 10} 条略")
        else:
            print("  索引中的 GHSA 均已包含在本次拉取结果内。")

    # ---- 官方支持矩阵 ----
    supported = fetch_supported_versions(token)
    if supported:
        print("\n== Cosmos 官方支持矩阵（docs release-family） ==")
        for mod, ver, replaced, _repo in watch:
            comp = SUPPORTED_COMPONENTS.get(mod)
            if not comp:
                continue
            row = supported.get(comp)
            if not row:
                print(f"  {mod} {ver}: 支持表中无此组件")
                continue
            status = support_status(ver, row)
            print(
                f"  {mod} {ver}: {status} "
                f"(supported={row.get('supported') or '-'}, "
                f"security only={row.get('security patches only') or '-'}, "
                f"eol={row.get('no longer patched') or '-'})"
            )

    # ---- OSV 版本级交叉核对（可选） ----
    if args.osv:
        osv_hits = query_osv([(m, v) for m, v, _p, _r in watch])
        print("\n== OSV 版本级命中（模块级，含未被调用的包；与仓库公告互补） ==")
        if osv_hits is None:
            print("  查询失败。")
            any_fail = True
        elif not osv_hits:
            print("  无命中。")
        else:
            for key in sorted(osv_hits):
                ids = [v.get("id") for v in osv_hits[key]]
                print(f"  {key}: {len(ids)} 条 -> {', '.join(ids)}")

    if hits == 0:
        print("\n未命中已知仓库级公告。")
    else:
        cosmos_hits = sum(1 for _m, r in hit_mods if r in REPO_MODULES)
        print(
            f"\n共 {len(hit_mods)} 个模块命中 {hits} 条公告"
            f"（Cosmos 生态 {cosmos_hits} 个模块，其他依赖 {len(hit_mods) - cosmos_hits} 个模块），请评估升级版本。"
        )
    return 1 if hits else (2 if any_fail else 0)


if __name__ == "__main__":
    sys.exit(main())
