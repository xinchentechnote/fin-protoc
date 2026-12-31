# fin-protoc

[English](readme-en.md) | 简体中文

fin-protoc 是一个强大的多语言协议编译器，可将 PacketDSL 协议定义转换为可执行的二进制报文序列化/反序列化代码，支持 **Java**、**Rust**、**Lua（Wireshark）**、**Go**、**Python**、**C++**、**Zig** 和 **C** 八种编程语言。

开发者只需定义一次二进制通信协议，即可在多个平台上获得一致且类型安全的实现，从而免去为每种目标语言手工编写协议编解码代码这一繁琐且易出错的过程。

---

在现代分布式系统中，尤其是**金融交易**、**游戏**和**网络通信**领域，二进制协议对性能敏感的应用至关重要。然而，跨多种语言实现同一协议面临着一系列挑战：

- **代码重复**：需要在多种语言中编写并维护序列化/反序列化逻辑
- **一致性风险**：各语言实现之间的协议漂移（protocol drift）可能引发隐蔽的 bug
- **开发开销**：协议的每次变更都需要同步更新所有语言的实现
- **测试复杂度**：确保所有实现行为完全一致，需要大量的跨语言测试

---

fin-protoc 通过提供单一事实来源（single source of truth）的协议定义来解决上述问题，并为每种目标语言生成优化过的、符合语言习惯的代码。

## 架构总览

fin-protoc 采用三段式编译流水线：先使用 ANTLR 生成的组件解析 DSL 文件，再通过访问者模式（visitor pattern）将语法树转换为内部模型，最后由可插拔的生成器产出各语言的代码。

```mermaid
graph TB
    subgraph "输入层"
        A[PacketDSL 文件]
    end

    subgraph "解析层"
        B[ANTLR Lexer]
        C[ANTLR Parser]
        D[语法树]
    end

    subgraph "模型层"
        E[访问者模式]
        F[BinaryModel]
    end

    subgraph "代码生成"
        G[Java 生成器]
        H[Rust 生成器]
        I[Lua 生成器]
        J[Go 生成器]
        K[Python 生成器]
        L[C++ 生成器]
        M[Zig 生成器]
        N[C 生成器]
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

## 核心组件

### 解析器架构

解析系统使用 ANTLR 4.13.2 从 `PacketDsl.g4` 语法文件生成词法分析器与语法分析器。`PacketDslLexer` 负责词法分析（36 种 token 类型），`PacketDslParser` 实现了覆盖各类语法结构的 13 条语法规则。

### 访问者模式

访问者模式将 ANTLR 语法树转换为强类型的 Go 数据结构。`PacketDslVisitorImpl` 通过专门的方法处理各类上下文：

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

### 多语言代码生成

[解析器](internal/parser) 负责解析和格式化 DSL。[命令行](cmd/compile.go) 将通过校验的 [BinaryModel](internal/model) 交给选中的语言包。八个语言包各自实现 [Generator 接口](internal/codegen/generator.go)，共享类型信息和字段遍历逻辑。生成器只返回文件名和内容，所有选中的生成器都成功后，命令行才开始逐个写入文件。

新增目标语言时，在 [internal/codegen](internal/codegen) 下创建独立包，在命令行的 `compileTargets` 中注册构造函数和参数，并补充语言包单元测试与[跨语言集成测试](scripts/verify_codegen.sh)。

运行 `go test ./cmd -run '^$' -bench 'Benchmark(Generate|Publish)' -benchmem` 可分别测量八种语言的代码生成开销，以及全部文件不变、仅一个文件改变和全部文件改变时的发布开销。其中 `BenchmarkGenerateLarge` 使用 32 个各含 32 个字段的报文，按语言统计生成耗时和内存分配，不计解析和文件写入。

| 语言    | 输出                  | 关键特性                                  |
| ------- | --------------------- | ----------------------------------------- |
| Java    | BinaryCodec 类        | Netty ByteBuf 集成、JUnit 测试            |
| Rust    | BinaryCodec trait     | 零拷贝序列化、bytes crate                 |
| Lua     | Wireshark 解析器      | TCP 端口绑定、ProtoField 定义             |
| Go      | 带方法的结构体        | 原生 Go 序列化                            |
| Python  | 带方法的类            | Python 序列化                             |
| C++     | 带方法的类            | C++ 序列化支持                            |
| Zig     | 带 tag 联合的结构体   | 解码零拷贝、`binary_codec` Zig 模块       |
| C       | 结构体 + kind 枚举/union | C11、解码零拷贝、无第三方依赖            |

## 字段类型系统

DSL 支持多种字段类型，并映射到各语言的特定类型：

```mermaid
graph LR
    subgraph "DSL 类型"
        A[基础类型]
        B[复合类型]
        C[匹配字段]
    end

    subgraph "基础类型"
        D["u8, u16, u32, u64"]
        E["i8, i16, i32, i64"]
        F["string, char[n]"]
    end

    subgraph "复合类型"
        G["repeat 字段"]
        H["嵌套对象"]
        I["metadata 字段"]
    end

    subgraph "匹配字段"
        K["键值匹配"]
    end

    A --> D
    A --> E
    A --> F
    B --> G
    B --> H
    B --> I
    C --> K
```

## 使用方法

主要入口是 compile 命令，它处理 DSL 文件并生成目标语言代码：

```bash
# 生成 rust 代码
fin-protoc -f input.dsl -r ./src
# 生成 lua（Wireshark）代码
fin-protoc -f input.dsl -l ./src
# 生成 java 代码
fin-protoc -f input.dsl -j ./src
# 生成 go 代码
fin-protoc -f input.dsl -g ./src
# 生成 python 代码
fin-protoc -f input.dsl -p ./src
# 生成 c++ 代码
fin-protoc -f input.dsl -c ./src
# 生成 zig 代码
fin-protoc -f input.dsl -z ./src
# 生成 c 代码
fin-protoc -f input.dsl -C ./src
```

### 生成前检查

运行 `fin-protoc compile -f input.dsl` 可以检查语法和字段引用，无需指定输出目录。生成 Lua、Python 或 C++ 时，协议还需要声明一个 `root packet`。

- 报文可以引用后面声明的报文。对象、内联对象、`repeat` 和 `match` 不能构成循环引用。错误信息会列出引用路径。
- C++ 和 Python 会把内联类型和顶层类型放在同一作用域。请确保生成后的类型名互不重复。例如，Python 会把 `Trade_Info` 和 `TradeInfo` 都转成 `TradeInfo`。编译器会在写入文件前报告冲突的两处位置。
- 每个 `match` 使用一个已声明的标量字段。同一字段只能用于一次分支选择。整数和单字节 `char` 使用范围内的十进制数字，`010` 与 `10` 是同一个键。字符串键必须加双引号，`"010"` 保留前导零，长度按 UTF-8 字节计算。
- 每个字段只能声明一次 `@tag` 和一种补位方式。`@lengthOf` 和 `@calculatedFrom` 不能重复或同时使用，写在字段前后都适用。
- 校验和字段必须是整数。内置算法 `CRC16` 使用 `u16`，`CRC32` 和 `SSE_BIN` 使用 `u32`，`SZSE_BIN` 使用 `i32`。

**输出文件保护**　不同语言可以共用目录，但生成文件不能重名，也不能覆盖输入文件。例如，Go 的 `Trade` 测试文件与 `TradeTest` 源文件都会使用 `trade_test.go`。编译器会报告冲突，遇到这种情况请修改报文名。

重复编译时，编译器会逐字节比较已有文件和生成结果。内容相同的文件保留原有修改时间，即使文件只读也无需替换。编译器会先暂存所有新增或有变化的文件，再逐个替换。替换失败时，它会尝试恢复旧文件并撤销本次新建的文件。如果恢复失败，错误信息会指出保留的备份位置。单个文件的替换是原子的，整批输出不保证在进程中断或断电时同时生效。

参见[小端报文示例](internal/parser/testdata/envelope/envelope.dsl)。当 `Kind` 为 10、`Price` 为 `0x01020304` 时，报文字节为 `04 00 0a 04 03 02 01`。`@lengthOf(Body)` 只统计消息体的 4 个字节。

**Go 小端协议升级注意事项**　旧版 Go 运行库可能用小端写入列表个数、用大端写入多字节数值。新生成的代码统一使用小端。对于[列表报文示例](internal/parser/testdata/envelope/list_block.dsl)，`[0x0102, 0x0304]` 对应 `06 00 02 00 02 01 04 03`。如果现网报文的最后四个字节为 `01 02 03 04`，请协调收发两端一起升级，并保留旧版解码器读取历史数据。

部分旧版 Go 运行库也会把对象列表的元素个数写成大端。[嵌套报文示例](internal/parser/testdata/nested_match.dsl) 中，两个交易对象的 `u16` 个数现在编码为 `02 00`。如果线上使用 `00 02`，请同步升级收发两端，历史数据仍需用原解码器读取。

## 应用生态

fin-protoc 编译器已在多个语言实现中落地应用，以确保二进制协议定义与编解码逻辑的一致性：

- [`fin-proto`](https://github.com/xinchentechnote/fin-proto)

  - 综合性金融协议库
  - 支持上交所（SSE）、深交所（SZSE）及风控协议
  - 含 Wireshark 用的 Lua 解析器

- [`fin-proto-rs`](https://github.com/xinchentechnote/fin-proto-rs)

  - 高性能 Rust 二进制编解码
  - 零拷贝序列化/反序列化
  - 支持上交所（SSE）、深交所（SZSE）及风控协议
  - 内置单元测试基础设施

- [`fin-proto-go`](https://github.com/xinchentechnote/fin-proto-go)

  - 协议的 Go 原生实现
  - 标准化的 codec 接口
  - 模块化、按交易所划分的架构
  - 该仓库已被集成进 [`gt-auto`](https://github.com/xinchentechnote/gt-auto)——一个面向金融系统（网关、撮合引擎等）的自动化测试工具

- [`fin-proto-cpp`](https://github.com/xinchentechnote/fin-proto-cpp)

  - 高效的 C++ 实现
  - 支持上交所（SSE）、深交所（SZSE）及风控协议
  - 经过优化的序列化逻辑

- [`fin-proto-java`](https://github.com/xinchentechnote/fin-proto-java)

  - Java 二进制协议 codec
  - Netty ByteBuf 集成
  - Gradle 构建系统
  - 兼容 Java 17+

- [`fin-proto-py`](https://github.com/xinchentechnote/fin-proto-py)

  - 面向金融协议的 Python 实现
  - 支持上交所（SSE）、深交所（SZSE）及风控协议
  - 提供易用的解析与序列化 API

- [`fin-proto-runtime-bin-zig`](https://github.com/xinchentechnote/fin-proto-runtime-bin-zig)

  - 二进制协议 Zig 运行时（`binary_codec` 模块），对齐 fin-proto-runtime-bin-rs 语义
  - 解码零拷贝：字符串直接借用输入缓冲区
  - 内置 CRC16/CRC32/SSE_BIN/SZSE_BIN 校验和服务

- [`fin-proto-sse-bin-zig`](https://github.com/xinchentechnote/fin-proto-sse-bin-zig)

  - 上交所流式二进制协议 v0.57 的 Zig 实现，src/ 由 fin-protoc `-z` 生成
  - 与 fin-proto-sse-bin-rs 逐字节兼容（相同输入编码出相同报文）
  - 生成代码自带 round-trip 测试，`zig build test` 即可验证

- [`fin-proto-szse-bin-zig`](https://github.com/xinchentechnote/fin-proto-szse-bin-zig)

  - 深交所 Binary 交易数据接口规范（Ver1.29）的 Zig 实现，u32 长度前缀 + SZSE_BIN 校验和
  - 与 fin-proto-szse-bin-rs 逐字节兼容（Logon、NewOrder 已做字节级对比）

- [`fin-proto-risk-bin-zig`](https://github.com/xinchentechnote/fin-proto-risk-bin-zig)

  - RBP 风控二进制协议 v0.2.0 的 Zig 实现
  - `tests/golden` 引擎侧 golden 帧互通测试：解码 → 逐字段断言 → 重编码字节级一致

- [`fin-proto-runtime-bin-c`](https://github.com/xinchentechnote/fin-proto-runtime-bin-c)

  - 二进制协议 C11 运行时库，与 Rust/Zig 运行时语义对齐
  - 解码零拷贝：字符串以指针+长度借用输入缓冲；无第三方依赖
  - 内置 CRC16/CRC32/SSE_BIN/SZSE_BIN 校验和服务

- [`fin-proto-sse-bin-c`](https://github.com/xinchentechnote/fin-proto-sse-bin-c)

  - 上交所流式二进制协议 v0.57 的 C 实现，src/ 由 fin-protoc `-C` 生成
  - 与 fin-proto-sse-bin-rs 逐字节兼容

- [`fin-proto-szse-bin-c`](https://github.com/xinchentechnote/fin-proto-szse-bin-c)

  - 深交所 Binary 交易数据接口规范（Ver1.29）的 C 实现，u32 长度前缀 + SZSE_BIN 校验和

- [`fin-proto-risk-bin-c`](https://github.com/xinchentechnote/fin-proto-risk-bin-c)

  - RBP 风控二进制协议 v0.2.0 的 C 实现，生成代码自带 round-trip 测试

- [`fin-proto-vscdoe`](https://github.com/xinchentechnote/fin-proto-vscdoe)

  - 面向协议开发的 Visual Studio Code 扩展
  - 直观的语法高亮
  - 代码格式化
  - 代码补全
  - 错误提示

- [`fin-proto-plugin`](https://github.com/xinchentechnote/fin-proto-plugin)

  - fin-proto 的 IntelliJ IDEA 插件
  - 与 fin-protoc 的 .so 文件集成

这些项目共同展示了 fin-protoc 如何让协议定义在不同技术生态之间共享、并保持一致的执行行为。

## 说明

该代码库展现了结构清晰的编译器架构：解析、模型转换与代码生成三个阶段职责分明。ANTLR 集成提供了健壮的语法处理能力，访问者模式让转换逻辑保持整洁，多语言生成器系统则保证了跨平台产物的一致性。

[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/xinchentechnote/fin-protoc)
