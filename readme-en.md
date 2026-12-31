# fin-protoc

English | [简体中文](readme.md)

fin-protoc is a powerful multi-language protocol compiler that transforms PacketDSL definitions into executable code for binary packet serialization and deserialization across eight programming languages: **Java**, **Rust**, **Lua (Wireshark)**, **Go**, **Python**, **C++**, **Zig**, and **C**.

This tool enables developers to define binary communication protocols once and generate consistent, type-safe implementations across multiple platforms, eliminating the tedious and error-prone process of writing protocol codecs manually for each target language.

---

In modern distributed systems, especially in **financial trading**, **gaming**, and **network communication**, binary protocols are essential for performance-critical applications. However, implementing the same protocol across multiple programming languages presents significant challenges:

- **Code duplication**: Writing and maintaining serialization/deserialization logic in multiple languages
- **Consistency risks**: Protocol drift between language implementations can cause subtle bugs
- **Development overhead**: Protocol changes require updates across all language implementations
- **Testing complexity**: Ensuring all implementations behave identically requires extensive cross-language testing

---

fin-protoc addresses these challenges by providing a single source of truth for protocol definitions that generates optimized, idiomatic code for each target language.

## Architecture Overview

The fin-protoc system follows a three-stage compilation pipeline: parsing DSL files using ANTLR-generated components, transforming parse trees into internal models via the visitor pattern, and generating language-specific code through pluggable generators. [2](#0-1)

```mermaid
graph TB
    subgraph "Input Layer"
        A[PacketDSL Files]
    end

    subgraph "Parsing Layer"
        B[ANTLR Lexer]
        C[ANTLR Parser]
        D[Parse Tree]
    end

    subgraph "Model Layer"
        E[Visitor Pattern]
        F[BinaryModel]
    end

    subgraph "Code Generation"
        G[Java Generator]
        H[Rust Generator]
        I[Lua Generator]
        J[Go Generator]
        K[Python Generator]
        L[C++ Generator]
        M[Zig Generator]
        N[C Generator]
    end

    A --> B
    B --> C
    C --> D
    D --> E
    E --> F
    F --> G
    F --> H
    F --> I
    F --> J
    F --> K
    F --> L
    F --> M
    F --> N
```

## Core Components

### Parser Architecture

The parsing system uses ANTLR 4.13.2 to generate lexer and parser components from the PacketDsl.g4 grammar file [3](#0-2) . The `PacketDslLexer` handles tokenization with 36 token types, while the `PacketDslParser` implements 13 parser rules for different grammar constructs [4](#0-3) .

### Visitor Pattern Implementation

The visitor pattern transforms ANTLR parse trees into strongly-typed Go data structures [5](#0-4) . The `PacketDslVisitorImpl` processes different context types through specialized methods:

```mermaid
classDiagram
    class PacketDslVisitor {
        <<interface>>
        +VisitPacket()
        +VisitPacketDefinition()
        +VisitFieldDefinition()
        +VisitMatchField()
    }

    class PacketDslVisitorImpl {
        +BinModel BinaryModel
        +VisitPacket()
        +VisitPacketDefinition()
        +VisitFieldDefinition()
        +VisitInerObjectField()
    }

    class BinaryModel {
        +PacketsMap map[string]Packet
        +MetaDataMap map[string]MetaData
        +Options map[string]string
    }

    PacketDslVisitor <|-- PacketDslVisitorImpl
    PacketDslVisitorImpl --> BinaryModel
```

### Multi-Language Code Generation

The [parser](internal/parser) parses and formats DSL input. The [CLI](cmd/compile.go) passes the validated [BinaryModel](internal/model) to each selected language package. All eight packages implement the [Generator interface](internal/codegen/generator.go) and share type information and field traversal helpers. Each generator returns file names and contents. The CLI starts writing files only after all selected generators succeed.

To add a language, create a package under [internal/codegen](internal/codegen), register its constructor and flags in `compileTargets`, and add package tests and [cross-language integration checks](scripts/verify_codegen.sh).

Run `go test ./cmd -run '^$' -bench 'Benchmark(Generate|Publish)' -benchmem` to measure code generation across all eight languages and publication with zero, one, or all files changed. `BenchmarkGenerateLarge` measures each language separately on 32 packets with 32 fields each. It excludes parsing and file I/O.

| Language | Output               | Key Features                             |
| -------- | -------------------- | ---------------------------------------- |
| Java     | BinaryCodec classes  | Netty ByteBuf integration, JUnit tests   |
| Rust     | BinaryCodec traits   | Zero-copy serialization, bytes crate     |
| Lua      | Wireshark dissectors | TCP port binding, ProtoField definitions |
| Go       | Structs with methods | Native Go serialization                  |
| Python   | Classes with methods | Python serialization                     |
| C++      | Classes with methods | C++ serialization support                |
| Zig      | Tagged-union structs | Zero-copy decode, `binary_codec` module  |
| C        | Structs + kind enum/union | C11, zero-copy decode, no third-party deps |


## Field Type System

The DSL supports various field types with language-specific mappings:

```mermaid
graph LR
    subgraph "DSL Types"
        A[Primitive Types]
        B[Complex Types]
        C[Match Fields]
    end

    subgraph "Primitive Types"
        D["u8, u16, u32, u64"]
        E["i8, i16, i32, i64"]
        F["string, char[n]"]
    end

    subgraph "Complex Types"
        G["repeat field"]
        H["nested objects"]
        I["metadata fields"]
    end

    subgraph "Match Fields"
        K["key-value matching"]
    end

    A --> D
    A --> E
    A --> F
    B --> G
    B --> H
    B --> I
    C --> K
```

## Usage

The primary interface is through the compile command, which processes DSL files and generates target language code :

```bash
# generate code for rust
fin-protoc -f input.dsl -r ./src
# generate code for lua (Wireshark)
fin-protoc -f input.dsl -l ./src
# generate code for java
fin-protoc -f input.dsl -j ./src
# generate code for go
fin-protoc -f input.dsl -g ./src
# generate code for python
fin-protoc -f input.dsl -p ./src
# generate code for c++
fin-protoc -f input.dsl -c ./src
# generate code for zig
fin-protoc -f input.dsl -z ./src
# generate code for c
fin-protoc -f input.dsl -C ./src
```

### Validation before generation

Run `fin-protoc compile -f input.dsl` to check syntax and references without writing files. Lua, Python and C++ generation also require a `root packet`.

- Packets can refer to later declarations. A cycle through objects, inline objects, `repeat` or `match` produces an error that shows the reference path.
- C++ and Python emit inline types in the same scope as top-level packets. Use distinct names after target-specific conversion. For example, Python converts both `Trade_Info` and `TradeInfo` to `TradeInfo`. The compiler reports both locations before writing files.
- Each `match` uses a previously declared scalar field. A field can select only one `match` in its packet. Integer and single-byte `char` keys use in-range decimal digits, so `010` and `10` are the same key. String keys require double quotes. The string `"010"` keeps its leading zero. Lengths count UTF-8 bytes.
- A field accepts at most one `@tag` and one padding annotation. Use at most one of `@lengthOf` and `@calculatedFrom`, whether written before or after the field.
- Checksums require integer fields. Use `u16` for `CRC16`, `u32` for `CRC32` and `SSE_BIN`, and `i32` for `SZSE_BIN`.

**Output protection** Languages can share a directory if each output has a distinct path and none overwrites the input. For example, the Go test for `Trade` and the source for `TradeTest` both use `trade_test.go`. Rename one of the packets to resolve the conflict.

On repeat builds, the compiler compares existing files with the generated bytes. Identical files keep their modification times, even when read-only. The compiler stages all new or changed outputs before replacing files one at a time. If a replacement fails, it attempts to restore previous files and remove newly published ones. If restoration fails, the error reports the retained backup path. Each replacement is atomic. A process interruption or power loss can leave a partially updated batch.

In the [little-endian example](internal/parser/testdata/envelope/envelope.dsl), a `Kind` of 10 and a `Price` of `0x01020304` produce `04 00 0a 04 03 02 01`. The `@lengthOf(Body)` field counts only the four bytes of the body.

**Upgrading little-endian Go protocols.** Earlier Go runtimes may have written list counts in little-endian order and multibyte numeric elements in big-endian order. Newly generated code uses little-endian order for both. In the [list example](internal/parser/testdata/envelope/list_block.dsl), `[0x0102, 0x0304]` produces `06 00 02 00 02 01 04 03`. If the last four bytes in your existing messages are `01 02 03 04`, upgrade senders and receivers together and keep the previous decoder for historical data.

Some older Go runtimes also wrote object list counts in big-endian order. In the [nested example](internal/parser/testdata/nested_match.dsl), a list of two trades now has the `u16` count `02 00`. If your messages use `00 02`, upgrade both endpoints together and retain the original decoder for stored messages.

## Applications

The fin-protoc compiler has been applied across multiple language implementations to ensure consistent binary protocol definitions and codec logic:

- [`fin-proto`](https://github.com/xinchentechnote/fin-proto)

  - A comprehensive financial protocol library
  - Supports SSE, SZSE, and risk protocols
  - Includes Lua dissectors for Wireshark

- [`fin-proto-rs`](https://github.com/xinchentechnote/fin-proto-rs)

  - High-performance binary codec in Rust
  - Zero-copy serialization/deserialization
  - Supports SSE, SZSE, and risk protocols
  - Includes unit testing infrastructure

- [`fin-proto-go`](https://github.com/xinchentechnote/fin-proto-go)

  - Native Go implementation of the protocols
  - Standardized codec interface
  - Modular, exchange-specific architecture
  - This repository has been integrated into the [`gt-auto`](https://github.com/xinchentechnote/gt-auto) repository, an automated testing tool for financial systems(gateway,engine and so on)

- [`fin-proto-cpp`](https://github.com/xinchentechnote/fin-proto-cpp)

  - Efficient C++ implementation
  - Protocol support for SSE, SZSE, risk
  - Optimized serialization logic

- [`fin-proto-java`](https://github.com/xinchentechnote/fin-proto-java)

  - Binary protocol codec for Java
  - Netty ByteBuf integration
  - Gradle build system
  - Java 17+ compatible

- [`fin-proto-py`](https://github.com/xinchentechnote/fin-proto-py)

  - Python implementation for financial protocols
  - SSE, SZSE, and risk protocol support
  - Easy-to-use parsing and serialization API

- [`fin-proto-runtime-bin-zig`](https://github.com/xinchentechnote/fin-proto-runtime-bin-zig)

  - Zig runtime for binary protocols (the `binary_codec` module), aligned with fin-proto-runtime-bin-rs
  - Zero-copy decoding: strings borrow directly from the input buffer
  - Built-in CRC16/CRC32/SSE_BIN/SZSE_BIN checksum services

- [`fin-proto-sse-bin-zig`](https://github.com/xinchentechnote/fin-proto-sse-bin-zig)

  - Zig implementation of the SSE streaming binary protocol v0.57; src/ is generated by fin-protoc `-z`
  - Byte-for-byte compatible with fin-proto-sse-bin-rs (identical packets for identical input)
  - Generated code ships round-trip tests, verified with `zig build test`

- [`fin-proto-szse-bin-zig`](https://github.com/xinchentechnote/fin-proto-szse-bin-zig)

  - Zig implementation of the SZSE binary trading interface (Ver1.29): u32 length prefixes + SZSE_BIN checksum
  - Byte-for-byte compatible with fin-proto-szse-bin-rs (Logon and NewOrder verified)

- [`fin-proto-risk-bin-zig`](https://github.com/xinchentechnote/fin-proto-risk-bin-zig)

  - Zig implementation of the RBP risk binary protocol v0.2.0
  - Golden-frame interop tests in `tests/golden`: decode → field assertions → byte-identical re-encode

- [`fin-proto-runtime-bin-c`](https://github.com/xinchentechnote/fin-proto-runtime-bin-c)

  - C11 runtime for binary protocols, aligned with the Rust/Zig runtimes
  - Zero-copy decoding: strings borrow from the input buffer; no third-party dependencies
  - Built-in CRC16/CRC32/SSE_BIN/SZSE_BIN checksum services

- [`fin-proto-sse-bin-c`](https://github.com/xinchentechnote/fin-proto-sse-bin-c)

  - C implementation of the SSE streaming binary protocol v0.57; src/ is generated by fin-protoc `-C`
  - Byte-for-byte compatible with fin-proto-sse-bin-rs

- [`fin-proto-szse-bin-c`](https://github.com/xinchentechnote/fin-proto-szse-bin-c)

  - C implementation of the SZSE binary trading interface (Ver1.29): u32 length prefixes + SZSE_BIN checksum

- [`fin-proto-risk-bin-c`](https://github.com/xinchentechnote/fin-proto-risk-bin-c)

  - C implementation of the RBP risk binary protocol v0.2.0; generated code ships round-trip tests

- [`fin-proto-vscdoe`](https://github.com/xinchentechnote/fin-proto-vscdoe)

  - Visual Studio Code extension for protocol development
  - Intuitive syntax highlighting
  - Code formatting
  - Code completion
  - Error reporting

- [`fin-proto-plugin`](https://github.com/xinchentechnote/fin-proto-plugin)

  - intellij idea plugin for fin-proto
  - integration with fin-protoc .so file

Together, these projects demonstrate how fin-protoc enables protocol definitions to be shared and consistently executed across different ecosystems.

## Notes

The codebase demonstrates a well-structured compiler architecture with clear separation between parsing, model transformation, and code generation phases. The ANTLR integration provides robust grammar processing, while the visitor pattern enables clean transformation logic. The multi-language generator system allows consistent code generation across diverse target platforms.

[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/xinchentechnote/fin-protoc)
