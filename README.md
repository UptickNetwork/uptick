<!--
parent:
  order: false
-->

<div align="center">
  <h1> Uptick Network </h1>
</div>

<!-- TODO: add banner -->

<div align="center">
  <a href="https://github.com/UptickNetwork/uptick/releases/latest">
    <img alt="Version" src="https://img.shields.io/github/tag/UptickNetwork/uptick.svg" />
  </a>
  <a href="https://github.com/UptickNetwork/uptick/blob/main/LICENSE">
    <img alt="License: Apache-2.0" src="https://img.shields.io/github/license/UptickNetwork/uptick.svg" />
  </a>
  <a href="https://pkg.go.dev/github.com/UptickNetwork/uptick">
    <img alt="GoDoc" src="https://godoc.org/github.com/UptickNetwork/uptick?status.svg" />
  </a>
  <a href="https://goreportcard.com/report/github.com/UptickNetwork/uptick">
    <img alt="Go report card" src="https://goreportcard.com/badge/github.com/UptickNetwork/uptick"/>
  </a>
  <a href="https://bestpractices.coreinfrastructure.org/projects/5018">
    <img alt="Lines of code" src="https://img.shields.io/tokei/lines/github/UptickNetwork/uptick">
  </a>
</div>
<div align="center">
  <a href="https://codecov.io/gh/UptickNetwork/uptick">
    <img alt="Code Coverage" src="https://codecov.io/gh/UptickNetwork/uptick/branch/main/graph/badge.svg" />
  </a>
  <a href="https://twitter.com/uptickproject">
    <img alt="Twitter Follow Uptick" src="https://img.shields.io/twitter/follow/uptickproject"/>
  </a>
</div>

Uptick Network is building a business-focused Web3 infrastructure and ecosystem for the real economy. Our open platform supports a full range of NFT and RWA standards, with a strong emphasis on advanced Web3 business protocols and services, along with the multi-chain and cross-chain interoperability.

Through Uptick Infrastructure, Uptick Marketplace, and the Uptick Ecosystem, our mission is to bring fairness, transparency, and economic sovereignty into everyday life, shaping the next generation of the internet.

Uptick Chain is a blockchain network built on the [Cosmos SDK](https://github.com/cosmos/cosmos-sdk/), specifically designed to support NFTs and RWAs. It offers integrated support for the Ethereum Virtual Machine (EVM) and is part of the Inter-Blockchain Communication (IBC) network. Uptick Chain is fully interoperable with both EVM and IBC chains, aligning with the vision of an interconnected 'Internet of Blockchains'.

<img alt="uptick" src="https://github.com/UptickNetwork/uptick/blob/main/uptick.jpg">

**Note**: Requires [Go 1.26.12+](https://golang.org/dl/)

## v0.4.0 Highlights

The v0.4.0 release upgrades the core stack and adds full NFT interoperability:

- **Native NFT <-> ERC721 conversion** via the new `x/erc721` module, including IBC transfers of ERC721 tokens.
- **Native NFT <-> CW721 conversion** via the new `x/cw721` module, including IBC transfers of CW721 tokens.
- **EVM engine migration** to [`cosmos/evm`](https://github.com/cosmos/evm) `x/vm` (go-ethereum v1.16) with time-based hardfork activation (Shanghai/Cancun/Prague) and native EIP-7702 `SetCodeTx` support.
- **IBC upgrade** from ibc-go v8 to v10 (capability module removed) and Cosmos SDK v0.53, `wasmd` v0.61 (wasmvm v3).
- **ERC20 conversion** is now provided by `cosmos/evm`'s `x/erc20` module through the ERC20 IBC middleware.
- **Automatic EVM chain-id** derivation from genesis / `--chain-id` so JSON-RPC `eth_chainId` matches the EIP-155 id.

See the [CHANGELOG](./CHANGELOG.md) for the full list of changes and the
[node upgrade guide](./docs/guides/upgrades/upgrade_node.md) for upgrade instructions.

## Installation

For prerequisites and detailed build instructions please read the [Installation](https://upticknft.gitbook.io/uptick-network-documentation/guides/quickstart/installation) instructions. Once the dependencies are installed, run:

```bash
make install
```

Or check out the latest [release](https://github.com/UptickNetwork/uptick/releases).

## Quick Start

To learn how the Uptick works from a high-level perspective, go to the [Introduction](https://upticknft.gitbook.io/uptick-network-documentation/concepts/introduction/overview) section from the documentation. You can also check the instructions to [Run a Node](https://upticknft.gitbook.io/uptick-network-documentation/guides/quickstart/run_node).

[More info about Uptick Network >]( https://www.uptick.network/infohub.html)
## Community

The following chat channels and forums are a great spot to ask questions about Uptick:
* [Validator Support >](https://discord.com/channels/781005936260939818/946721096399482951)
* [ Tech Support >](https://discord.com/channels/781005936260939818/943431354639601715)
* [Telegram >](https://t.me/uptickproject)
* [Discord >](https://discord.com/invite/teqX78VZUV)
* [Medium >](https://uptickproject.medium.com)
* [X >](https://x.com/uptickproject)

## Contributing

Looking for a good place to start contributing? Check out some [`good first issues`](https://github.com/UptickNetwork/uptick/issues).

For additional instructions, standards and style guides, please refer to the [Contributing](./CONTRIBUTING.md) document.


