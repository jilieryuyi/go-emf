# go-emf 完整协议支持开发计划

> 状态：规划基线（2026-12-26）
>
> 目标：将 `github.com/jilieryuyi/go-emf` 建设为独立、跨平台、纯 Go 的 EMF 引擎，以 Microsoft [MS-EMF] 和配套 [MS-EMFPLUS] 规范为协议依据，最终达到定义范围内 **100% 记录类型覆盖、字段级解析验证、状态语义正确、可执行绘制语义完整、可回归验证**。
>
> 本文是持续更新的工程路线图，不代表下列功能已经实现。每个阶段必须以代码、测试和验收证据关闭。

## 1. 目标与完成定义

### 1.1 总体目标

1. 完整读取并验证 EMF 文件头、记录流、记录边界、记录数量、EOF、句柄表及所有规范定义的数据结构。
2. 覆盖 MS-EMF 规范定义的全部记录类型（包括状态记录、对象记录、绘图记录、位图记录、文本记录、色彩管理、注释和扩展记录）。
3. 正确维护 GDI 设备上下文（DC）、对象句柄、保存/恢复栈、映射模式、坐标变换、裁剪区域、路径和绘制状态。
4. 对每种有视觉或状态语义的记录执行规范定义的行为；不得把未实现的记录静默忽略并报告成功。
5. 完整支持位图/DIB、ROP、AlphaBlend、TransparentBlt、渐变、调色板、字体与文本布局等复杂语义。
6. 独立实现 EMF+ 解析和回放（按 MS-EMFPLUS 单独建立记录矩阵），正确处理 EMF+ only、dual、兼容 EMF 记录及其组合。
7. 提供 renderer-neutral 的核心 API；SVG、栅格及宿主适配器与协议解析核心解耦。
8. 在 Windows、Linux、macOS 上使用纯 Go 构建和测试；系统 GDI 只能作为可选对照 oracle，不得成为核心正确性的必要条件。
9. 建立规范条款—记录类型—解析器—执行器—测试样本的可追踪矩阵，所有定义范围项目均有通过证据。

### 1.2 “100% 支持”的验收定义

只有同时满足以下条件，才可对外宣称 100% 支持：

- **类型覆盖 100%**：规范定义的每一种 EMR/EMF+ Record 均登记在覆盖矩阵中，具有明确处理策略和自动化测试。
- **结构覆盖 100%**：每个记录的固定字段、可变长度数组、偏移/长度对、对齐要求、保留字段和边界约束均被解析或验证。
- **语义覆盖 100%**：所有状态变更、对象操作和绘图行为均按规范执行；有意忽略的记录必须有规范依据，且仍验证结构与状态副作用。
- **错误覆盖完整**：畸形输入返回可定位错误，不得静默截断、越界、panic 或部分成功。
- **组合覆盖**：不仅单条记录测试，还要验证记录序列、对象选择/删除、SaveDC/RestoreDC、裁剪、变换、路径、混合模式和 EMF/EMF+ 交互。
- **视觉回归**：规范样例和真实文件集的输出有基准图像或可解释差异；差异阈值、字体环境和渲染器配置固定。
- **独立性**：核心模块不依赖 `penpilot/render`、Windows GDI 或其他宿主应用私有包。
- **跨平台**：目标平台构建、单元测试、模糊测试语料回归均通过。

> “认识某个记录编号”不等于“支持该记录”。“不绘制”也不总是错误：规范定义为无视觉效果的记录可采用显式 no-op，但必须解析其结构、验证约束并执行其状态语义（若有）。

### 1.3 规范范围与边界

- 主协议：MS-EMF（Enhanced Metafile Format）。
- 扩展协议：MS-EMFPLUS（Enhanced Metafile Plus），单独建模、单独统计，不把 EMF+ Comment 的存在检测当成 EMF+ 支持。
- 文件容器、外部图像编解码器、字体文件解析和颜色配置文件解析可通过可插拔接口实现；接口必须定义错误、资源限制和确定性行为。
- 对规范保留编号、未来扩展记录和厂商私有 Comment：保证安全识别、长度校验、原始数据保留及可配置兼容策略；不虚构其未知语义。此项不计入已发布规范记录的语义覆盖率，但必须进入前向兼容测试。
- 参考规范的具体版本、勘误和章节号应在每个子任务开工时记录到覆盖矩阵，避免只依赖记忆或二手资料。

## 2. 当前基线（2026-12-28 源码审阅）

以下是规划起点，不是完整审计结论：

| 子系统 | 当前观察 | 目标 |
|---|---|---|
| 文件识别/头部 | 有 EMF 识别和部分头字段读取 | 完整头结构、签名、版本、字节数、记录数、句柄数、描述串、像素格式/EOF 偏移等校验 |
| 记录流 | Play 按 Size 迭代；非法 size/越界时 break，最终仍返回 nil | 严格记录边界、EOF、计数和偏移验证；错误可定位 |
| EMR 分发 | `records.go` 有大量记录常量；`playRecord` 只实现其中一部分 | 每种规范记录显式分类、解析、执行或规范允许的 no-op |
| DC 状态 | 已有映射、颜色、部分变换、Save/Restore、对象等 | 完整 GDI DC 状态、精确栈语义及所有状态记录 |
| 图元与路径 | 常见线、多边形、椭圆、矩形和部分路径 | 完整曲线、PolyDraw、区域、路径变换/展宽/裁剪等 |
| 位图 | 已有部分 DIB、StretchDIBits、BitBlt/PatBlt | 完整 DIB 变体、全部相关 blit、ROP3/ROP4、Alpha/透明、掩码与渐变 |
| 文本 | 有 ExtTextOutA/W 基础实现 | 字符集、字体映射、对齐、间距、dx/PDY、裁剪/不透明矩形、布局和转义完整 |
| 色彩管理/调色板 | 未见完整处理链 | ICM、颜色空间、配置文件、调色板生命周期及相关记录 |
| EMF+ | 已实现纯 Go 独立解析器、对象表、状态、绘图、图像、文本、路径、变换及 dual 模式；PathGradient 已增加边界采样/颜色插值/WrapMode 的部分回放 | 独立完整解析器、对象表、状态、绘图、图像、文本、路径、变换及 dual 模式 |
| 渲染 API | 渲染后端为纯 Go 独立实现（SVG/栅格），无宿主私有包依赖 | 公开 renderer-neutral API 和独立 SVG/栅格后端 |
| 测试 | 语句覆盖率 100%，含 29 个基准与 4 个 fuzz 目标回归语料 | 规范矩阵测试、畸形输入、模糊测试、跨平台和真实文件回归 |

## 3. 技术路线与架构原则

### 3.1 分层架构

建议逐步收敛为以下层次，迁移期间保留必要兼容 API：

1. **container / parser**：文件头、记录流、偏移、长度、校验和/版本信息（若规范定义）、安全资源限制。
2. **record schema**：每个 EMR/EMF+ 记录的独立结构解析器；解析结果不直接绘制。
3. **semantic interpreter**：按序执行记录，管理 DC、句柄对象、路径、区域、坐标空间和协议状态。
4. **display list / drawing model**：将语义转换为平台无关绘制命令，保留混合、裁剪、变换和图层语义。
5. **renderer interfaces**：SVG、栅格及外部 renderer 实现；不得反向依赖宿主私有包。
6. **adapters**：`penpilot` 等宿主集成独立放置，不能成为核心 module 的编译依赖。
7. **EMF+ interpreter**：作为并列解释器，通过明确的 EMF Comment/dual-stream 协调层接入。

### 3.2 关键工程约束

- 解析阶段与绘制阶段分离；解析结构不能因 Device 为 nil 而跳过验证。
- 所有偏移/长度使用安全算术，先检查溢出再切片；为记录大小、句柄数、数组数量、图像尺寸设资源上限。
- 每条记录拥有统一的 RecordContext（记录类型、绝对偏移、记录序号、原始字节、版本/协议模式）。
- 解析器返回明确错误；执行器返回错误或诊断，不再用静默 return 隐藏畸形记录。
- 对不支持的语义返回可识别的 UnsupportedFeature/UnsupportedRecord 错误或诊断，提供严格模式和显式兼容模式；默认行为不能伪报成功。
- 句柄表严格区分对象类型、创建、选择、删除、stock object、无效句柄和生命周期。
- 保存/恢复 DC 必须复制规范要求的全部状态，避免浅拷贝共享可变对象。
- 坐标转换、矩阵乘法顺序、整数舍入、负宽高、单位换算统一实现并测试。
- 核心 API 只依赖标准库及经过审查的通用小依赖；避免引入平台限定实现。
- 不为追求覆盖率而牺牲可读性：每一类记录按规范语义实现共享 helper，避免巨大 switch 内重复解析。

## 4. 分阶段开发计划

阶段按依赖顺序推进；可并行的规范研究、样本收集和测试建设可交错开展。每个阶段完成后更新第 5 节矩阵及本节状态。

### P0 — 规范基线、覆盖矩阵和质量门禁

**目标：** 建立可追踪的完整范围，确保后续没有遗漏。

任务：
- [ ] 固定 MS-EMF、MS-EMFPLUS 规范版本和勘误基线，记录章节、字段结构、语义和约束（本轮选用 MS-EMF 18.0、MS-EMFPLUS 20.0，均为 2024-04-23 发布版；勘误核对待完成）。
- [ ] 从规范枚举自动/人工双重核对全部 EMR RecordType，不以当前 `records.go` 常量作为唯一清单。
- [ ] 为每种记录登记：编号、名称、章节、最小/固定长度、可变字段、偏移规则、状态副作用、绘图副作用、处理等级、实现文件、测试文件。
- [ ] 对所有记录分类：文件/控制、DC 状态、对象/句柄、路径/图元、区域/裁剪、位图/ROP、文本/字体、色彩/调色板、注释/扩展、保留/未知。
- [ ] 建立覆盖率统计工具，分别统计结构解析、语义执行、自动测试，不允许单一数字掩盖短板。
- [ ] 建立统一错误类型和诊断等级（malformed、unsupported、resource limit、compatibility warning）。
- [ ] 收集微软规范样例、公开 EMF 文件、办公文档嵌入样本和跨平台 golden corpus；记录来源、授权和预期输出。
- [x] 建立 fuzz、race、跨平台构建和最小回归 CI。

验收：
- 覆盖矩阵包含规范枚举中的全部记录，数量由规范基线自动校验。
- 所有记录均有明确状态，未实现项不得留空。
- 新增记录常量或规范清单变更时，CI 能发现矩阵未登记项。

### P1 — 文件结构、记录流和安全解析

**目标：** 任何合法 EMF 文件都能完整、安全解析；任何非法结构都能准确失败。

任务：
- [x] 完整解析 EMR_HEADER 的所有字段，包括 Header、描述字符串、可选像素格式/开放 GL 数据及其偏移长度关系。
- [ ] 验证 Signature、Version、nBytes、nRecords、nHandles、Bounds、Frame、Device、Millimeters、Micrometers 等字段之间的一致性。
- [x] 完整解析 EMR_EOF 及 palette entries、偏移/长度和 EOF 位置约束。
- [x] 统一记录迭代器：记录头、Size 最小值、DWORD 对齐、边界、记录计数、EOF 必须性/位置规则。
- [ ] 所有可变数组、字符串、DIB、Comment 数据都执行整数溢出、范围、对齐、重叠/别名及资源上限检查。
- [x] 明确支持合法的尾随数据/兼容情形，非法尾随数据产生诊断或错误。
- [x] 提供 Parse/Validate/Iterate API，解析与回放可以独立使用。
- [x] 将当前 Play 遇到非法 size/越界时静默 break 的行为改为可定位错误；确保 endPlayback 在错误路径也安全执行。
- [x] 为畸形输入建立稳定错误偏移、记录序号、记录类型信息。

测试：
- [ ] 最短头、截断头、错误签名、错误版本、非法 nBytes/nRecords/nHandles。
- [ ] 记录 size 为 0、1、7、8、非对齐、超文件尾、整数溢出。
- [ ] 缺失/重复/过早 EOF，EOF 偏移错误，记录数不匹配。
- [x] 每个偏移长度字段的负面测试、边界刚好合法测试。
- [x] fuzz 头部、单条记录和完整记录流；确保无 panic、无超限分配。

### P2 — DC、坐标变换、对象和状态记录完整实现

**目标：** 后续图形记录在正确的 GDI 状态下执行。

任务：
- [ ] 完整实现所有映射模式及窗口/视口原点、范围、比例变换。
- [ ] 完整实现 World Transform 的初始化、设置、左右乘、身份矩阵及矩阵顺序。
- [ ] 实现 GraphicsMode、Layout、ArcDirection、MiterLimit、BrushOrigin、MapperFlags、ColorAdjustment 等状态。
- [ ] 完整实现背景/文本颜色、背景模式、填充模式、ROP2、StretchBltMode、TextAlign、TextJustification 等状态。
- [ ] 实现 DC Save/Restore 的正负索引规则和所有状态成员的正确复制/恢复。
- [ ] 完整实现句柄表上限、句柄复用、stock object、创建/选择/删除合法性。
- [ ] 实现 Pen、Brush、Font、Palette、ColorSpace、Region 等对象类型和生命周期。
- [ ] 明确状态记录的合法顺序、默认值和无效参数处理。

测试：
- [ ] 每条状态记录单测（输入字段、状态变化、非法参数）。
- [ ] SaveDC/RestoreDC 嵌套、正负索引、跨对象/路径状态恢复。
- [ ] 句柄创建—选择—删除—复用和非法句柄序列。
- [ ] 变换组合顺序、各映射模式、负范围、零分母和精度边界。

### P3 — 几何图元、路径、区域与裁剪

**目标：** 所有矢量绘制记录和路径状态语义完整。

任务：
- [ ] 覆盖所有 32-bit/16-bit PolyBezier、Polygon、Polyline、To、PolyPoly 变体。
- [x] 实现 EMR_POLYDRAW/EMR_POLYDRAW16 的 MOVETO/LINETO/三点 BEZIERTO、PT_CLOSEFIGURE 和当前位置语义；严格模式拒绝非法点类型/不完整曲线组，兼容模式生成诊断。
- [ ] 完整实现 Arc、ArcTo、AngleArc、Chord、Pie、方向、当前点更新和路径内行为。**2026-12-29 已补齐弧族记录层采样、方向、ARCTO 当前点/路径内行为、Raster 闭合描边、后端 evenOdd 及极值防护；2026-12-30 补 `ARC`/`CHORD`/`PIE` 在 `inPath` 时经 `appendFigure` 写入 pending path 而不立即绘制、`ROUNDRECT`/`ELLIPSE` 同样支持 `inPath`；仍未完成 GraphicsMode 对弧的 MUST、SETARCDIRECTION 对 ELLIPSE/RECTANGLE/ROUNDRECT 的影响、亚像素/GDI 差分与完整规范审计。**
- [ ] 完整实现 Begin/End/Abort/Close、FlattenPath、WidenPath、FillPath、StrokePath、StrokeAndFillPath、SelectClipPath。**2026-12-30 已补 `BEGINPATH…ENDPATH` 录制期语义（几何记录与 `SETPIXELV` 例外、`ROUNDRECT`/`ELLIPSE`/`ARC` 族入路径）、`FILLPATH`/`STROKEPATH`/`STROKEANDFILLPATH` 消费后复位、`ABORTPATH` 丢弃并清 widened、`WIDENPATH` 逐段四边形加宽并按非零环绕填充、`SELECTCLIPPATH` 设备空间路径裁剪（Raster）；仍未完成：统一 Path 数据模型、GDI 等价精度（曲线展平/加宽端帽连接斜接虚线/抗锯齿）、矢量后端裁剪与完整规范审计。**
- [ ] 统一 Path 数据模型，支持曲线、闭合子路径、填充规则、变换、裁剪和路径边界。**2026-12-30 局部：`pathBuffer` 增 `widened` 标记与曲线展平（`flattenCubic` 8 段）、`lineSegments`；设备空间 `clipPathRegion` 快照；仍为本地近似，未完成统一模型目标。**
- [ ] 实现 Region 创建/组合/填充/框架/反转/绘制与删除。
- [ ] 实现 Intersect/Exclude/Offset/SetMeta/ExtSelectClipRgn 等全部裁剪操作和组合模式。**2026-12-30 局部：新增 `clip_expr.go`（`clipNode` 表达式树：Unbounded/Rects/Path/And/Or/Xor/Diff，rect 随变换重算、路径快照固化），Raster 全部绘制入口接入 `inClip`/`clipBounds`；`SETMETARGN` 在表达式下 no-op、`EXTSELECTCLIPRGN` 空 RgnCopy 清裁剪但保留旧元区域；旋转/剪切下 rect 节点为 AABB 近似，矢量后端不消费裁剪。**
- [ ] 完整实现线帽、线连接、虚线、几何画笔、画刷图案、hatch、brush origin 和 miter。
- [ ] 处理空图元、重复点、极大坐标、退化矩形、反向矩形和精确舍入规则。

测试：
- [ ] 每条记录有结构和语义测试。
- [ ] 路径操作序列测试、复杂曲线、裁剪交并差组合测试。**2026-12-30 新增 `clip_path_mask_test.go`、`clip_path_widen_test.go`、`clip_path_expr_test.go`、`clip_path_stream_test.go`、`clip_path_renderer_test.go` 共 27 个顶层测试覆盖掩码位索引、widened 点集/填充/复位、裁剪表达式组合与缓存、真实 wire 流与变换缩放、矢量后端忽略裁剪等；复杂曲线与 GDI 差分仍缺。**
- [ ] 16-bit/32-bit 对应记录输出一致性测试。
- [ ] golden SVG/栅格样例和边界坐标测试。

### P4 — DIB、位图传输、ROP 与高级合成

**目标：** 所有位图记录按规范正确解码和合成，不以“能显示图片”作为完成。

任务：
- [ ] 完整支持 BITMAPINFOHEADER 及规范覆盖的后续 DIB header 变体。
- [ ] 支持 1/2/4/8/16/24/32 bpp、索引色/真彩色、调色板、bitfields、alpha mask、行跨度、bottom-up/top-down。
- [ ] 处理压缩格式、RLE、色彩表、掩码、像素偏移和截断错误。
- [ ] 完整实现 CreateDIBPatternBrush、MonoBrush、PatternBrush 和所有位图画刷路径。
- [ ] 实现 BITBLT、STRETCHBLT、MASKBLT、PLGBLT、SETDIBITSTODEVICE、STRETCHDIBITS 的全部字段与操作语义。
- [ ] 实现 ROP3/ROP4 真值表运算，区分源、目标、画刷、掩码；删除当前对未知 ROP 退化为画刷覆盖的近似行为。
- [ ] 实现 AlphaBlend、TransparentBlt 的 AlphaFormat、BlendFunction、透明色、预乘 alpha 等规则。
- [ ] 实现 GradientFill 的矩形/三角形模式、顶点颜色插值及边界规则。
- [ ] 实现所有涉及位图的源/目标坐标、裁剪、镜像、负尺寸和拉伸模式。
- [ ] 资源限制：图像最大宽高、总像素、解压后字节数和累计内存。

测试：
- [ ] 每种 DIB header、bpp、压缩和方向的 fixture。
- [ ] ROP3/ROP4 真值表穷举或等价属性测试。
- [ ] AlphaBlend/TransparentBlt 边缘 alpha 与颜色空间测试。
- [ ] 多源/掩码/裁剪/拉伸组合测试。
- [x] 恶意尺寸、解压炸弹、溢出和截断 fuzz。

### P5 — 文本、字体与字符布局

**目标：** 正确执行 EMF 的文本输出和字体状态，不只解码 UTF-16 字符串。

任务：
- [x] 完整实现 EXTCREATEFONTINDIRECTW 及字体对象字段（LOGFONTW 全部字段解析入 `fontObj`；渲染使用 height/face/weight/italic，其余字段保留）。
- [x] 实现 EXTTEXTOUTA/W 全部选项：字符串偏移、字符数、矩形、ETO 标志、dx/PDY、字体方向、对齐和当前点更新（ETO_GLYPH_INDEX 按规范跳过绘制；escapement/orientation 仅记录）。
- [x] 支持 POLYTEXTOUTA/W 多段文本输出及各段独立选项/间距。
- [x] 支持 SMALLTEXTOUT 的标志、矩形、字符编码（ETO_SMALL_CHARS）及紧凑布局。
- [ ] 实现字体映射、字体替代策略、字符集/代码页、ANSI 解码和 UTF-16 错误处理（当前 ANSI 按单字节直通，UTF-16 使用 `utf16.Decode` 替换非法代理项；字体映射器尚未实现）。
- [ ] 实现字符额外间距、字距、基线、水平/垂直字体方向、escapement/orientation、weight/italic/underline/strikeout（间距/基线已实现；weight/italic 传递给渲染器；underline/strikeout/escapement/orientation 仅为近似忽略）。
- [x] 正确实现 ETO_OPAQUE、ETO_CLIPPED、ETO_GLYPH_INDEX、ETO_RTLREADING、ETO_PDY 等选项。
- [x] 明确字体度量接口，分离布局与 renderer 字体绘制；固定字体 fallback 和测试环境（布局数学独立于 `text_layout.go`）。
- [x] 覆盖文本颜色/背景色、文本对齐、更新当前位置、裁剪和映射变换的组合。

测试：
- [x] A/W 编码、多语言、代理项、非法序列、空字符串。
- [x] dx 与 PDY、负间距、旋转/倾斜字体、对齐模式组合。
- [x] 多段 PolyTextOut、Opaque/Clipped、RTL、GlyphIndex。
- [x] 固定测试字体下的文本布局 golden tests；无字体时验证确定性 fallback（当前为确定性像素字形回归，未建立外部字体 golden 文件）。

### P6 — 调色板、色彩管理、颜色空间和其他记录

**目标：** 补齐非主流但规范定义的协议语义，避免剩余记录成为永久黑洞。

任务：
- [ ] Create/Select/Set/Resize/Realize Palette 及 PaletteEntries 生命周期和颜色映射。
- [ ] ICMODE、ColorAdjustment、ColorSpace A/W 创建/选择/删除及关联对象。
- [ ] ICM Profile A/W 的偏移长度、配置文件字节和链接/嵌入模式。
- [ ] ColorMatchToTargetW、ColorCorrectPalette、SetLinkedUFIs、ForceUFI Mapping 等记录的完整字段和语义。
- [ ] PixelFormat、OpenGL/GLS 记录、Escape/NamedEscape/DrawEscape/ExtEscape 的规范处理策略。
- [ ] 对设备相关、驱动相关或平台专属操作提供明确可插拔接口；无后端时报告 unsupported，而不是静默假成功。
- [ ] 对规范要求忽略的保留/元数据记录执行结构校验并登记 no-op 原因。
- [ ] 对 Comment 解析应用程序标识、公开注释、私有注释、压缩/嵌入数据和 EMF+ 数据。

测试：
- [ ] 每个记录结构解析、状态影响或 no-op 依据测试。
- [ ] Palette/ColorSpace 对象生命周期和 Save/Restore 组合。
- [ ] Profile 偏移、长度、编码、缺失/错误配置文件。
- [ ] Escape/GLS 在有/无后端下的明确结果。

### P7 — EMF+ 协议完整实现与 EMF/EMF+ 组合

**目标：** 完整支持 MS-EMFPLUS 定义范围，并正确处理嵌入 EMF 的各种模式。

任务：
- [ ] 建立 EMF+ Comment record parser：标识、版本、记录头、类型、标志、大小、数据大小和对齐。
- [ ] 实现 EMF+ Header、EndOfFile、GetDC 及 dual/only 模式状态机。
- [ ] 建立 EMF+ 对象表：Brush、Pen、Path、Region、Image、Font、StringFormat、ImageAttributes、CustomLineCap 等规范对象。
- [ ] 实现 Save/Restore、BeginContainer/EndContainer、SetWorldTransform/Multiply/Reset/Translate/Scale/Rotate 等状态与变换记录。
- [ ] 实现 FillRects、DrawRects、FillPolygon、DrawLines、FillEllipse、DrawEllipse、FillPie、DrawPie、DrawArc、DrawBezier、DrawBeziers、DrawCurve、DrawClosedCurve、FillClosedCurve、FillPath、DrawPath、FillRegion、DrawImage、DrawString、DrawDriverString 等绘制记录。
- [ ] 实现图像属性、裁剪、合成模式、插值模式、像素偏移、单位、页面变换、文本渲染提示和抗锯齿状态。
- [ ] 实现压缩/未压缩图像数据、DPI、像素格式和资源边界。
- [ ] 实现 EMF+ dual 模式中 GetDC 与后续 EMF 记录的协调，保证状态切换和输出顺序正确。
- [ ] 处理未知 EMF+ 记录、保留标志和版本兼容；不能破坏后续记录同步。
- [ ] 移除对 Windows GDI fallback 的正确性依赖；可保留为可选对照测试工具。

测试：
- [ ] 每种 EMF+ RecordType 和对象类型结构/语义测试。
- [ ] EMF+ only、dual、GetDC 切换、嵌套状态和对象生命周期。
- [ ] 图片、文字、路径、渐变、透明度、裁剪及变换 golden tests。
- [ ] Windows/Linux/macOS 相同输入输出的可重复性测试。

### P8 — 核心独立化、渲染器和公共 API

**目标：** 将 go-emf 做成消费者可独立安装和复用的模块。

任务：
- [x] 从核心包移除 `penpilot/render` 直接依赖（当前 `device_render.go`、`raster.go` 等是重点审计对象）。
- [ ] 设计公开、稳定的 Renderer/Canvas/Path/Text/Image/State 接口，不暴露内部 `deviceContext`。
- [ ] 将 EMF 解析、语义解释、display list 与 SVG/raster 后端分离。
- [ ] 提供独立 SVG 后端和纯 Go 栅格后端；如引入第三方库，评估许可证、跨平台、色彩和字体行为。
- [ ] 定义 ParseOptions、PlaybackOptions、Limits、Diagnostics、StrictMode、UnsupportedPolicy。
- [ ] 提供 Validate、Inspect、Records、Replay、RenderSVG、RenderImage 等清晰 API（具体签名以兼容性评审为准）。
- [ ] 保留已有导出 API 的兼容包装层，并提供迁移说明和弃用周期。
- [ ] 设计 context cancellation、并发安全、重复回放、资源释放和错误语义。
- [ ] 更新 README、示例、GoDoc、版本策略和独立消费者集成测试。

测试：
- [ ] 独立临时 Go module 执行 `go get`、`go test`、SVG/PNG 示例。
- [x] 确认依赖图无 `penpilot` 私有模块、Windows syscall 或 cgo 必需依赖。
- [ ] 对外 API 示例在 CI 中编译运行。
- [ ] 旧 API 兼容性测试和宿主项目迁移回归。

### P9 — 规范符合性、差分验证与发布验收

**目标：** 用证据关闭 100% 支持目标。

任务：
- [ ] 对覆盖矩阵每项执行最终审查：字段、约束、状态、副作用、错误行为和测试均可追踪。
- [ ] 建立 MS-EMF/MS-EMFPLUS 记录级测试覆盖报表，逐项链接测试。
- [ ] 用 Windows GDI/其他可信实现作为差分 oracle（仅在可用环境），把差异归类为规范歧义、字体差异、renderer 差异或实现 bug。
- [ ] 对公开样本集、真实 Office/图表/工程图/设计软件文件执行批量回归。
- [ ] 对 SVG 和栅格输出分别检查结构差异与像素差异。
- [x] 完成 fuzz corpus、长期 fuzz、崩溃/超时/内存上限回归。
- [ ] 完成 Linux、Windows、macOS 的构建和测试；Windows fallback 不得成为必要路径。
- [x] 完成安全审查、性能基准、内存基准和 API 稳定性审查。
- [ ] 更新支持声明：逐项公布 EMF/EMF+ 覆盖情况、限制、已知差异和测试证据。
- [ ] 只有矩阵全部达到验收标准后才标记 100%；否则按真实数据报告百分比和未完成项。

发布门槛：
- [ ] 规范定义 EMR 结构解析覆盖率 100%。
- [ ] 规范定义 EMR 语义处理覆盖率 100%（包括有依据的 no-op）。
- [ ] EMF+ 定义范围记录/对象覆盖率 100%。
- [ ] 记录级自动测试覆盖率 100%，序列/组合测试覆盖关键状态交互。
- [ ] 所有 fuzz、跨平台、独立模块和真实文件回归门禁通过。
- [ ] 无未声明的静默忽略、近似降级或宿主依赖。

### 4.10 后续协议 100% 覆盖执行计划

规范基线暂定为 Microsoft 于 2024-04-23 发布的 [MS-EMF 18.0](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emf/91c257d7-c39d-4a36-9b1f-63e3f73d30ca) 与 [MS-EMFPLUS 20.0](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/5f92c789-64f2-46b5-9ed4-15a9bb0946c6)；完成勘误核对后锁定。不得用 Go 语句覆盖率替代协议覆盖率。

| 顺序 | 工作包 | 主要交付与完成门槛 |
|---|---|---|
| 0 | 基线与覆盖台账（P0） | 核对两份规范的全部 RecordType、对象类型和枚举；为每项登记章节、固定/可变字段、状态/绘图副作用、实现位置、测试与状态；测试或 CI 校验清单无遗漏。 |
| 1 | 结构与资源安全（P1） | 逐条验证固定长度、字段取值、偏移/长度、对齐、区间重叠、数量/尺寸上限；畸形数据在严格模式定位失败，兼容模式有明确诊断，不产生越界、panic 或超限分配。 |
| 2 | EMF 状态与对象（P2） | 补齐映射/变换、DC 状态、Save/Restore、句柄生命周期、调色板和颜色空间对象；记录序列测试证明状态转换及恢复正确。 |
| 3 | EMF 几何与绘制（P3） | 补齐所有图元、路径、区域、裁剪、笔帽/连接/用户线型和画刷；验证退化、负向、极值及组合行为。 |
| 4 | 位图与合成（P4） | 按 DIB header、bpp、压缩、ROP、alpha、渐变分层完成解码和合成；每个分支有 fixture/属性测试并校验资源界限。 |
| 5 | 文本与字体（P5） | 补齐字符集/代码页、字体替代、字形索引、方向/旋转、装饰和间距；SVG/栅格布局在明确的度量契约下分别验证。 |
| 6 | 颜色、设备记录与扩展（P6） | 补齐调色板、ICM/profile、PixelFormat、GLS、Escape、Comment；有语义的实现完整执行，无后端/设备能力时返回可识别 unsupported；规范 no-op 需登记依据并测试。 |
| 7 | EMF+ 与混合模式（P7） | 建立完整记录/对象台账，逐类型实现解析与语义；覆盖 only/dual、GetDC、状态栈、对象生命周期、EMF/EMF+ 交错序列。 |
| 8 | API 与后端验收（P8/P9） | 完成独立消费者、跨平台构建、fuzz/race、真实文件回归及 SVG/栅格 golden/differential；仅当台账所有项达到“测试完成”或有证据的“规范 no-op”才宣称 100%。 |

执行约束：每个改动批次限定在一个记录族/状态语义，先补会失败的测试，再实现；同步更新覆盖台账、路线图和 README 支持声明；通过定向测试、`go test ./... -count=1 -cover`、`go vet ./...` 后再提交推送。已知缺口优先队列：P0 机器可核验覆盖台账；P1 剩余 EMR 字段/区间审计；P2 Save/Restore 与坐标状态；P3 用户线型及路径/裁剪；P4 ROP/DIB 变体；P5 字体/字形；P6 颜色与设备扩展；P7 EMF+ 记录和对象全矩阵。


### 4.11 下一阶段执行计划（N1：机器可核验覆盖台账 + EMR 结构审计）

**阶段定位：** 当前代码已有广泛的 EMF/EMF+ 解析与回放能力，也已有 119 项 EMR 枚举和 58 项 EMF+ 记录名称回归；但现有路线图仍明确将 EMR 矩阵标为“待逐项审计”，且 EMF+ 对象子类型、字段语义、记录执行与组合行为尚未形成完整逐项证据链。因此当前不能给出可信的协议百分比，也不能把 Go 语句覆盖率 100% 当成协议覆盖率。

**N1-A：建立机器可核验的协议清单（先做，作为后续所有批次的入口）**
- [ ] 新增机器可读清单（建议 `docs/protocol-coverage.json`），分别登记 MS-EMF 18.0 与 MS-EMFPLUS 20.0 的记录、对象类型、规范枚举/位域；每项包含规范章节/URL、数值、名称、字段解析状态、语义状态、测试状态、实现文件、测试文件、备注。
- [ ] 清单必须区分 EMR 记录、EMF+ 记录、EMF+ 对象类型、对象数据子类型、枚举/标志位；不得把不同分母混成一个覆盖率。
- [ ] 编写校验测试：源码常量与规范清单双向对账；新增常量、遗漏记录、重复编号、未知状态、缺少测试链接均使 CI 失败。
- [ ] 生成独立统计：结构覆盖率、语义覆盖率、记录级测试覆盖率、对象/枚举约束覆盖率；总览只展示各分项，不用简单平均掩盖短板。
- [ ] 状态只能由证据晋级：`未审计 → 结构完成 → 语义完成 → 测试完成`；规范 no-op 必须有章节依据和无副作用测试；Unsupported 必须在严格模式可观测。

**已落地（N1-A 未完成）：** `docs/protocol-coverage.json` 已登记全部 119 项 EMR RecordType、58 项 EMF+ RecordType、10 项 EMF+ ObjectType、24 项 EMF+ 对象数据子类型，以及当前源码中识别的 219 项枚举/标志位（MS-EMF 105 项〔含依照 §2.1.5 ColorAdjustment、§2.1.19 Illuminant、§2.1.13 FloodFill 核对并登记的 CA_ 2 项、Illuminant 9 项、FloodFill 2 项，以及本批依据 LogPenEx 字段登记的 PS_COSMETIC/PS_ALTERNATE、PS_GEOMETRIC 与 HatchStyle 6 项；HatchStyle 的 GDI 章节交叉引用仍待核对〕、MS-EMFPLUS 114 项）；合计 430 条清单。`go test -run '^TestProtocolCoverageLedger$' -v` 输出按协议、类别、domain 分组的结构/语义/测试计数；测试会从 Go AST 解析源码常量（含 `iota`、别名和组合表达式）并与清单双向对账，按适用类别检查唯一值、规范基线、状态晋级规则及实现/测试文件和测试函数链接。现已有 77 条 MS-EMF 记录标记为“结构完成”：此前 42 条，继承批次登记 15 条固定宽度几何、像素与路径记录（`EMR_SETPIXELV`、`EMR_MOVETOEX`、`EMR_LINETO`、`EMR_ELLIPSE`、`EMR_RECTANGLE`、`EMR_ROUNDRECT`、`EMR_FILLPATH`、`EMR_STROKEANDFILLPATH`、`EMR_STROKEPATH`、`EMR_BEGINPATH`、`EMR_ENDPATH`、`EMR_CLOSEFIGURE`、`EMR_FLATTENPATH`、`EMR_WIDENPATH`、`EMR_ABORTPATH`），对象表批次 4 条记录（`EMR_SELECTOBJECT`、`EMR_CREATEPEN`、`EMR_CREATEBRUSHINDIRECT`、`EMR_DELETEOBJECT`），以及本批 2 条调色板效果记录（`EMR_REALIZEPALETTE`、`EMR_COLORCORRECTPALETTE`，仅本地固定 framing 与 Unsupported 策略）；其余 42 条 MS-EMF 记录保持“未审计”，全部 119 条记录的语义/测试状态仍为“未审计”。继承几何批次新增 `records_play_geom.go` 与 `geom_path_records_test.go`，四个新顶层测试为 `TestFixedGeomRecordsFraming`、`TestFixedGeomRecordsWireTruncation`、`TestFixedGeomRecordUnknownAndMalformedDeclaredBounds`、`TestSetPixelVReservedRejectedAtomically`：15 条统一校验固定字段、声明 Size 对齐/最小值/实有边界，允许对齐 padding 并忽略未声明尾随字节，严格拒绝与兼容 handler 跳过均不绘制、不改 DC/path，后续合法记录可恢复；`EMR_SETPIXELV` 的非零 `ColorRef.Reserved` 也在转换和绘制前原子拒绝。真实 wire 严格 scanner 可先行拒绝基本坏头；兼容 scanner 对这类错误可静默停止，handler 诊断由直接回放矩阵覆盖。合法回放沿用既有几何、像素及路径算法，相关旧回归按统一 framing 适配。继承批次的定向结果见第 11 节日志，非本批重新审计其全部结论；本批执行了最终全量回归，不据此宣称完整 GDI、曲线展平、圆角近似、复杂描边或全部记录语义/测试审计完成。本批新增 `records_play_objects.go`、`object_table_records_test.go` 与 `object_table_wire_test.go`：四条对象记录按本地固定长度政策解码 24/28/12 字节，严格定位 `ErrInvalidEMF`/`ErrTruncated`/`ErrResourceLimit` 且原子拒绝，兼容 handler 定位诊断并跳过且不破坏原有对象/选择；字段校验先于 `MaxObjects` 容量。真实 wire 验证合法创建/选择/替换/删除和 `EMR_RECTANGLE` 经 `RenderBackend` 的有限回调，覆盖实色 RGB、几何宽、SOLID/DASH、端帽/连接近似及 `BS_NULL`/`PS_NULL` 独立抑制，并验证未实现 stock 的 Unsupported 策略；该证据不外推到其它消费者、完整 GDI 生命周期、精确像素或全部样式语义。台账本批只更新这 4 条的结构状态、规范章节、实现/测试链接和 notes，继承 15 条的条目保留，其它域和源常量状态未改动。枚举/标志位尚未逐域对照规范以证明清单完整（MS-EMF 的 GDI 值章节交叉引用仍待确认），因此 `pendingKinds` 保留 `enumeration`、`flag`，`inventoryComplete` 保持 `false`，不得计算或宣称协议总百分比。本批 `records_play.go`/`names.go`/`palette_wire_test.go` 将两条调色板效果从历史占位收敛为本地固定 8/24 字节 framing：声明 Size 须 4 字节对齐、不小于固定字段、不超出实有数据且不声明额外扩展字节；畸形严格定位 `ParseError` 且不提交，兼容由 handler 定位诊断并跳过且不改变对象/调色板/快照，raw scanner 的既有限制不在本批改动。`EMR_COLORCORRECTPALETTE` 的 `nReserved` 未定义且未使用，不限制位型；不验证对象索引、条目范围或冲突规则。合法 framing 后设备映射与 WCS 校正仍未实现，严格按 `UnsupportedPolicy` 发出 `UnsupportedError`、定位警告或静默忽略，不是规范 no-op；`Diagnostics()` 跨重放累计而 DC 重新初始化。该有限结构/策略证据不宣称完整 GDI、WCS/ICC、索引色消费者或语义/测试审计完成。本批另将 11 条 escape/OpenGL/像素格式/UFI/ICM/颜色匹配记录收敛为 `records_play_escape.go` 的 `playEscapeEffectRecord`：按 MS-EMF §2.3 本地 framing 校验声明 Size 的 4 字节对齐、固定字段最小值与实有边界，并以 uint64 求和检查计数负载不越过声明 Size（`SETLINKEDUFIS` 的 count×8 防 32 位乘法回绕）；对齐 padding 与 Size 内未归属尾字节不解释，负载不解析、不分配。字段级 MUST 校验包括 `PIXELFORMAT` 的 nVersion=0x0001 及不得同时含 PFD_DOUBLEBUFFER/PFD_SUPPORT_GDI，`DRAWESCAPE`/`EXTESCAPE`/`NAMEDESCAPE` 的 iEscape 必须为 MetafileEscapes 值，`NAMEDESCAPE` 的 cjDriver 偶数且至少 2、仅检查 DriverName 末两字节为零（20 字节只是固定字段最小值，合法线帧至少 24），`COLORMATCHTOTARGETW` 的 dwAction 1..3 与 dwFlags 0/1；`GLSBOUNDEDRECORD.Bounds`、UFI 两字段与 Reserved、`SETICMPROFILEA/W.dwFlags` 不解释，ICM/颜色匹配的名字与数据 opaque，不校验终止符或偶数长度。畸形 framing 在严格模式定位 `ParseError`（`ErrInvalidEMF`/`ErrTruncated`）且不提交，兼容模式由 handler 定位诊断并跳过；raw scanner 既有限制保留（兼容对 raw Size<8 可静默停在 prefix）。有效 framing 后不实现任何打印机驱动 escape、OpenGL 调用、像素格式协商、字体链接、ICM/WCS/ICC 色彩语义，而按 `UnsupportedPolicy` Fail/Warn/Ignored 明示；`Diagnostics()` 跨重放累计而 DC 重新初始化。定向测试为 `TestEscapeEffectRecordsDirectFraming`、`TestEscapeEffectRecordsFields`、`TestEscapeEffectRecordsMetafileEscapes`、`TestEscapeEffectRecordsPayloadCoverage`、`TestEscapeEffectRecordsWirePolicies`、`TestEscapeEffectRecordsDefaultWarnsAndReplayResets`、`TestEscapeEffectRecordsWireMalformedFraming`，存量 `TestPlayRecordParams`/`TestPlayRecordNoOps` 适配回归。台账仅这 11 条更新章节/结构状态/文件与测试链接/notes，语义与测试状态保留未审计。本批（EMR_COMMENT 全族与头部/EOF 结构证据）新增 `records_play_comment.go`：`emf.go` 的 `recordVariableDataError` 无状态钩子与 Play 的 `playComment` 共用同一判定，补齐 EMR_COMMENT 全族 framing（12 字节固定字段，声明 Size 须 4 字节对齐、≥12 且覆盖 DataSize）、标识派发、EMFSPOOL 的 "TONE" 标识与至少一条内嵌记录、PUBLIC 子类型（BEGINGROUP 固定 28 字节与 UTF-16 描述界限、ENDGROUP、仅 Play 维护的可嵌套组配对、MULTIFORMATS 的 EmrFormat/EPS/EpsData 对齐/范围/重叠校验、WINDOWS_METAFILE 的 Reserved/Flags 按写入方 MUST-zero 强制与 WinMetafileSize 界限、保留 0x40/0x80 拒绝）、私有数据合法 no-op、良构但未实现的 EMFSPOOL/MULTIFORMATS/WMF/未知公共类型按 UnsupportedPolicy 明示，以及畸形在严格模式定位拒绝、兼容模式定位诊断后整条跳过；`emf.go` 的 Play 新增注释组深度/最外层标记与 EOF 后未闭合检查并在下一次 Play 重置，`records_play.go` 删除旧静默 `playComment`，`records_play_test.go` 的 `TestPlayCommentVariants` ①②改为严格 framing 拒绝断言；新增 `records_comment_test.go` 六个顶层 direct 测试与 `records_comment_wire_test.go` 五个顶层 wire 测试。台账这三条（`EMR_COMMENT`、`EMR_HEADER`、`EMR_EOF`）更新章节/结构状态/文件与测试链接/notes：`EMR_COMMENT` 为本批新实现；`EMR_HEADER`、`EMR_EOF` 为既有 P1 严格结构校验的证据补登记，本批不改其生产代码，其 Bounds/Frame/Device/Millimeters/Micrometers 一致性、nHandles 仅作上限检查、EOF palette 条目不复制不消费等缺口仍保留。本地取舍：WMF 的 Reserved/Flags 虽为阅读方 MUST be ignored，本地按写入方 MUST 为零强制拒绝；EPS EmrFormat.Version 仅对 EPS 签名要求为 1；非 EPS 零长数据只查对齐、不占区间且 Version 不解释；EMF+ 内部结构仍由既有 `playEMFPlus` 校验并在 Play 定位，本批不再解析。MS-EMF 记录结构 77/119、语义 0/119、测试 0/119，其余 42 条未审计，全部 430 条与 `inventoryComplete=false` 保留；语义与测试状态均未审计，不宣称 100%。

**N1-B：完成 EMR 文件结构与记录流审计（P1 收口）**
- [ ] 按 MS-EMF §2.3 的记录类别逐项核对全部记录的固定字段、可变字段、字段偏移、长度、对齐、保留字段、合法截断/尾随数据规则。
- [ ] 优先补齐 Header 的 Bounds/Frame/Device/Millimeters/Micrometers 一致性，以及 nBytes/nRecords/nHandles、EOF 位置/计数的严格与兼容模式边界。
- [ ] 逐记录族审计所有偏移/长度对、数组计数、字符串、DIB、Comment、Profile、Region 数据区间；验证越界、整数溢出、相互重叠、别名、截断及资源上限。
- [ ] 重点审计当前执行器中“长度不足直接 return”“非法数量直接 return”“缺失数据回退到其他绘制路径”的分支；区分合法空操作、畸形输入和未支持语义，禁止静默成功。
- [ ] 建立统一负面测试模板：最短合法、少 1 字节、声明长度超界、数量溢出、偏移落在头部、区间重叠、非对齐、未知枚举、额外尾随字节。
- [ ] 兼容 MS-EMF §2.3 对记录 4 字节对齐、尾部未定义扩展数据忽略、未使用字段可截断的规则；不可用“必须固定长度”误拒绝规范允许的合法记录。

**N1-C：先行关闭的记录族（按依赖顺序）**
1. Header/EOF/记录流：补齐剩余头字段一致性与 EOF/记录计数负面矩阵。
2. 对象创建记录：EXTCREATEPEN、DIB Pattern Brush、Palette、ColorSpace 的变长字段与对象句柄生命周期。
3. 位图与注释记录：BITBLT/STRETCHBLT/MASKBLT/PLGBLT/ALPHABLEND/TRANSPARENTBLT/GRADIENTFILL，以及 EMR_COMMENT/EMF+ Comment 的所有数据区间。
4. 文本记录：ANSI 代码页、UTF-16 非法代理项策略、GlyphIndex 与字体方向字段的结构/语义边界。
5. 其余状态、几何、区域、Escape/OpenGL 记录逐族补齐结构验证与 Unsupported/No-op 明确策略。

**N1-D：验收门槛**
- [ ] 清单数量与锁定规范枚举完全一致；所有定义项均有唯一 ID、章节和处理状态。
- [ ] 所有 EMR 记录至少达到“结构完成”或有依据的“规范 no-op”；未支持项不得伪装为完成。
- [ ] 结构负面测试覆盖每一种可变字段类别；fuzz 重点覆盖记录流、DIB、Comment、Profile 和 EMF+ 子流。
- [ ] `go test ./... -count=1`、`go test ./... -race`、`go vet ./...`、跨平台 build 及 fuzz corpus 回归通过。
- [ ] 提交时更新第 5/6 节矩阵、第 11 节日志及 CI 统计；在清单落地前，协议覆盖率标记为“未建立可信百分比”，不报估算数字。

**N1 完成后下一阶段：** P2 状态与对象语义。优先实现 DC 完整快照/恢复、映射模式与世界变换矩阵、对象句柄合法性，再推进 P3 几何路径和 P4 位图合成。P7 EMF+ 按独立清单并行推进，不得因 EMF 主线而从总目标中剔除。

## 5. EMR 记录覆盖矩阵

本矩阵先按规范记录类别列出当前代码常量对应的已知记录。它是审计工作表；P0 阶段必须逐条对照选定版本的 MS-EMF 枚举，补齐章节、字段长度、语义和测试链接。全局状态在机器可核验清单建立前仍为“待逐项审计”，不得推断为已支持；POLYDRAW 两种变体、弧族六条记录及多几何族 14 条记录已补齐执行语义和台账结构证据；本批另为 22 条固定宽度 DC 状态/变换记录补齐结构及有限行为证据，连同原有 `EMR_SETARCDIRECTION` 共 23 条纳入统一 framing/原子拒绝/位保真/快照与有限 SVG/Raster 回归。本批还为 15 条固定宽度几何、像素与路径记录（`EMR_SETPIXELV`、`EMR_MOVETOEX`、`EMR_LINETO`、`EMR_ELLIPSE`、`EMR_RECTANGLE`、`EMR_ROUNDRECT`、`EMR_FILLPATH`、`EMR_STROKEANDFILLPATH`、`EMR_STROKEPATH`、`EMR_BEGINPATH`、`EMR_ENDPATH`、`EMR_CLOSEFIGURE`、`EMR_FLATTENPATH`、`EMR_WIDENPATH`、`EMR_ABORTPATH`）补充统一 framing、严格/兼容原子拒绝、`EMR_SETPIXELV` 保留字节校验及有限的合法回放/恢复证据，矩阵行注明各自边界。上述条目的语义/测试状态仍按保守口径保留“未审计”（见第 11 节日志与台账 notes），不代表完整规范审计完成。本批另为 11 条 escape/OpenGL/像素格式/UFI/ICM/颜色匹配记录（§5.1 所列 `GLSRECORD`、`GLSBOUNDEDRECORD`、`PIXELFORMAT`、`FORCEUFIMAPPING`、`NAMEDESCAPE`、`DRAWESCAPE`、`EXTESCAPE`、`SETICMPROFILEA/W`、`SETLINKEDUFIS`、`COLORMATCHTOTARGETW`）补充显式 framing、字段级 MUST 校验与 UnsupportedPolicy 上报证据；这些记录不是 no-op，实际设备效果未实现，语义/测试仍未审计（见 §4.11、第 11 节日志与台账 notes）。EMF+ 对象/绘制语义由第 6 节单独维护。本批为 `EMR_COMMENT` 全族（EMFPLUS 委派、EMFSPOOL、PUBLIC 的 BEGINGROUP/ENDGROUP/MULTIFORMATS/WINDOWS_METAFILE 及私有/未知公共类型）补充显式 framing、字段级 MUST、可嵌套组配对与 UnsupportedPolicy 证据，并将 `EMR_HEADER`、`EMR_EOF` 的既有严格结构校验纳入台账“结构完成”；保留缺口见 §5.1 与台账 notes，语义/测试仍未审计。

状态定义：
- `未审计`：尚未基于规范与代码/测试完成逐项核验。
- `结构完成`：完整字段解析和约束校验通过。
- `语义完成`：状态/绘制语义通过。
- `测试完成`：独立测试、序列测试和必要 golden/fuzz 测试通过。
- `规范 no-op`：规范允许无可观察效果，仍须解析校验并证明无状态副作用。
- `不支持`：存在明确功能缺口；严格模式必须报告。

### 5.1 文件、控制、状态与对象

| 记录 | 类型 | 主要工作 |
|---|---:|---|
| EMR_HEADER | 1 | 按 §2.3.4.2 Figure 3 判定基础 88 字节 / Extension1 100 字节 / Extension2 108 字节头，解码全部 Header 字段与可选描述字符串；严格校验 Version `0x00010000`、Reserved、bOpenGL、像素格式描述符与描述的偏移/长度成对与互不重叠、nHandles 上限，扫描校验重复头、nBytes/nRecords 与到 EOF 的记录流一致；台账结构完成（本批仅补登记证据），Bounds/Frame/Device/Millimeters/Micrometers 间几何与单位一致性未校验、nHandles 不构建句柄表，语义/测试未审计 |
| EMR_EOF | 14 | 最小 20 字节，SizeLast 等于 Size；nPalEntries/offPalEntries 范围与 4 字节对齐、与头部 nPalEntries 一致；严格扫描要求 EOF 存在、遇 EOF 停止、仅允许全零尾随且 nBytes/nRecords 匹配；palette 条目仅做范围检查、不复制不消费，台账结构完成（本批仅补登记证据），语义/测试未审计 |
| EMR_COMMENT | 70 | 12 字节固定 framing（Size 4 字节对齐、≥12 且覆盖 DataSize；DataSize 仅计标识与参数、不含 padding）；私有/不足 4 字节负载为合法无副作用 no-op；EMF+ 标识委派既有 `playEMFPlus`；EMFSPOOL 校验 "TONE"(`0x544F4E46`) 与至少一条内嵌记录；PUBLIC 校验 BEGINGROUP(28 字节固定+UTF-16 描述界限)/ENDGROUP 字段与仅 Play 维护的可嵌套配对、MULTIFORMATS 的 EmrFormat/EPS/EpsData 对齐/范围/重叠、WINDOWS_METAFILE 的零 Reserved/Flags 与 WinMetafileSize，拒绝保留 0x40/0x80；良构 EMFSPOOL/MULTIFORMATS/WMF/未知公共类型按 UnsupportedPolicy 明示（非 no-op），嵌入字体/多格式图像/WMF 渲染未实现；畸形严格定位拒绝、兼容定位诊断后整条跳过；EMF+ 语义未审计，台账结构完成、语义/测试未审计 |
| EMR_SETBRUSHORGEX | 13 | 固定 16 字节 signed PointL（可负/极值），真实 wire 保存/恢复与全字段快照；既有图案/区域绘制读取 `brushOrg`，但本批无图案原点像素 wire 专项，语义/测试未审计 |
| EMR_SETMAPPERFLAGS | 16 | 12 字节 u32 原样位保真、真实 wire 与快照恢复；无字体映射消费者，仅状态/结构证据 |
| EMR_SETMAPMODE | 17 | 12 字节硬枚举 0..8，非法值不提交全部 DC；保存/恢复及 SCALE 本地门控，现有映射未按模式区分精度表，完整语义未审计 |
| EMR_SETBKMODE | 18 | 12 字节仅接受 TRANSPARENT/OPAQUE(1/2)，非法值原子拒绝；真实 wire 保存/恢复，无背景模式绘制消费者 |
| EMR_SETPOLYFILLMODE | 19 | 12 字节仅接受 ALTERNATE/WINDING(1/2)，非法原子拒绝；既有 Raster/后端消费者及新增真实 SVG 填充/恢复有限回归，语义/测试未审计 |
| EMR_SETROP2 | 20 | 12 字节硬枚举 1..16，逐合法值 wire 保存、非法原子拒绝；新增真实 Raster 像素仅 COPY/XORPEN，16 项像素/GDI 差分未验证 |
| EMR_SETSTRETCHBLTMODE | 21 | 12 字节任意 u32 原样保存/恢复与快照；无 StretchBlt/模式消费者，HALFTONE 未实现，仅状态/结构证据 |
| EMR_SETTEXTALIGN | 22 | 12 字节任意 bit 原样保存/恢复；既有文本对齐/UPDATECP 消费，本批无新文本渲染回归，未审计全部位组合语义 |
| EMR_SETCOLORADJUSTMENT | 23 | 颜色调整 DC 状态（ColorAdjustment 字段校验/保存恢复；不执行颜色数学或 STRETCH_HALFTONE 位图集成） |
| EMR_SETTEXTCOLOR | 24 | 12 字节 RGB 加 Reserved MUST 0（非零原子拒绝），独立保存/恢复；真实文本颜色消费者存在，本批仅状态/快照，未新增绘制回归 |
| EMR_SETBKCOLOR | 25 | 12 字节 RGB 加 Reserved MUST 0（非零原子拒绝），独立保存/恢复；既有 ETO_OPAQUE 文本背景消费，本批仅状态/快照 |
| EMR_SETMETARGN | 28 | 元区域保存与求交（首次将当前裁剪保存为元区域并重置当前裁剪；此后独立可空状态按 AND 组合，失败不改 clip/meta 且不绘制；定向回归覆盖。2026-12-30 起在表达式裁剪生效时本地为 no-op；状态未审计） |
| EMR_SETARCDIRECTION | 57 | 弧方向（默认逆时针；1/2 硬枚举，非法与畸形 framing 不提交）；沿用 ARC/ARCTO/CHORD/PIE 采样方向证据，补真实 wire 往返与全字段快照；ELLIPSE/RECTANGLE/ROUNDRECT 尚未接入，语义/测试未审计 |
| EMR_SETMITERLIMIT | 58 | 12 字节 u32 按 float32 位型转 float64，负零/次正规/无穷/NaN 位保真且可存/恢复；真实 SVG 正值 2.5/4.5 有限回归，仅 >0 部分消费，非所有值可渲染 |
| EMR_SETWORLDTRANSFORM | 35 | 32 字节 XForm 六 float32 小端存顺序，逐 raw bits 保存/恢复；独立仿射 oracle 与有限 SVG/Raster 映射回归，非任意非有限矩阵/GDI 差分 |
| EMR_MODIFYWORLDTRANSFORM | 36 | 36 字节 XForm + 模式 1..4；IDENTITY 忽略 payload，LEFT/RIGHT 按 GDI 存储顺序组合，SET 保 raw bits；非法拒绝、快照位保真及有限真实 SVG/Raster 回归，未完整审计 |
| EMR_SAVEDC | 33 | 保存 DC（恰为 8 字节头；独立快照保存裁剪/元区域及已覆盖 DC 状态，定向测试覆盖深拷贝隔离、畸形/额外字节与整流；未做完整槽位审计） |
| EMR_RESTOREDC | 34 | 恢复 DC（含 12 字节头及负相对选择器；-1 恢复最近快照，非正/极小/越界按严格或兼容策略处理且不提交，恢复覆盖裁剪/元区域与 DC 状态；未做完整规范审计） |
| EMR_SETLAYOUT | 115 | 12 字节 u32 原样保存/恢复与快照；布局方向/镜像未接入渲染，仅状态/结构证据，完整语义未审计 |
| EMR_SETTEXTJUSTIFICATION | 120 | 固定负载两 signed int32 原样保存/恢复（含负/极值）；无文本间距/断行消费者，仅状态/结构证据 |
| EMR_SETICMMODE | 98 | 12 字节硬枚举 1..4（4 为 ICM_DONE_OUTSIDEDC），非法原子拒绝；保存/恢复与快照，无 ICM 色彩管理消费者，仅结构状态证据 |
| EMR_CREATECOLORSPACE | 99 | 仅宽松创建空 data 的颜色空间对象身份；不解析 LogColorSpace/profile |
| EMR_SETCOLORSPACE | 100 | 仅宽松选择 DC 对象字段；无色彩管理消费者 |
| EMR_DELETECOLORSPACE | 101 | 仅宽松删除；当前不实现规范默认颜色空间与 ICC 生命周期 |
| EMR_CREATECOLORSPACEW | 122 | 仅宽松创建空 data 的对象身份；不解析 Unicode 名称/ICC，非完整实现 |
| EMR_SETICMPROFILEA | 112 | 有限本地 20 字节 framing（静态字段加 opaque 名字/数据计数；dwFlags 不解释，名字与数据不校验终止符/偶数）；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后 ICM 配置加载/应用未实现，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_SETICMPROFILEW | 113 | 有限本地 20 字节 framing（静态字段加 opaque 名字/数据计数；dwFlags 不解释，名字与数据不校验终止符/偶数）；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后 ICM 配置加载/应用未实现，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_COLORMATCHTOTARGETW | 121 | 有限本地 24 字节 framing：dwAction 仅 1..3、dwFlags 仅 0/1，cbName/cbData 只计数 opaque 名字与 ICC 数据；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后 WCS 匹配未实现，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_COLORCORRECTPALETTE | 111 | 有限本地固定 24 字节 framing：声明 Size 对齐/最小值/实有边界校验，严格定位拒绝不提交，兼容定位诊断跳过且无状态修改；`nReserved` 未定义未使用，不验证对象/范围/冲突规则。合法 framing 后 WCS 校正未实现，按 UnsupportedPolicy Fail/Warn/Ignored 明示，非规范 no-op；仅结构完成，语义/测试未审计 |
| EMR_SETLINKEDUFIS | 119 | 有限本地 20 字节固定字段加 count×8 UFI 计数（uint64 防回绕；Reserved/UFI 位型不解释）；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后字体链接/查找未实现，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_FORCEUFIMAPPING | 109 | 有限本地 16 字节 framing：ufi.Checksum/Index 任意位型合法且不解释；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后强制 UFI 字体映射未实现，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_PIXELFORMAT | 104 | 有限本地 48 字节 framing（含 40 字节 PFD）：nVersion 须 0x0001，dwFlags 不得同时含 PFD_DOUBLEBUFFER 与 PFD_SUPPORT_GDI，其余位型不解释；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后像素格式协商未实现，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_DRAWESCAPE | 105 | 有限本地 16 字节 framing：iEscape 须为 MetafileEscapes 枚举值，cjIn 只计数 opaque 转义输入；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后不调用打印机驱动，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_EXTESCAPE | 106 | 有限本地 16 字节 framing：iEscape 须为 MetafileEscapes 枚举值，cjIn 只计数 opaque 转义输入；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后不调用打印机驱动，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_NAMEDESCAPE | 110 | 有限本地 20 字节固定 framing 加 cjDriver/cjIn 计数：iEscape 须为 MetafileEscapes 值，cjDriver 偶数且至少 2（合法线帧至少 24 字节），仅检查 DriverName 末两字节为零，不解码名字/不查嵌入 NUL；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后不加载打印机驱动，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_GLSRECORD | 102 | 有限本地 12 字节 framing：cbData 只计数不解析 OpenGL 函数调用缓冲；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后不执行 OpenGL，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |
| EMR_GLSBOUNDEDRECORD | 103 | 有限本地 28 字节 framing：Bounds 建议性字段不校验，cbData 只计数不解析 OpenGL 绘制缓冲；畸形严格定位拒绝、兼容 handler 诊断跳过，合法 framing 后不执行 OpenGL，按 UnsupportedPolicy 明示且无副作用，非 no-op；仅结构完成，语义/测试未审计 |

### 5.2 坐标、裁剪、路径与几何

| 记录 | 类型 | 主要工作 |
|---|---:|---|
| EMR_SETWINDOWEXTEX | 9 | 16 字节 signed PointL-wire 解码为 SizeL，可负/极值，真实 wire 与快照恢复；既有 toDevice 映射及有限 SVG/Raster 手算像素回归，未证明全映射模式/GDI parity |
| EMR_SETWINDOWORGEX | 10 | 16 字节 signed PointL，可负/极值，真实 wire 与快照恢复；既有 toDevice 读取窗口/视口原点，有限 SVG/Raster 映射回归，未完成完整语义审计 |
| EMR_SETVIEWPORTEXTEX | 11 | 16 字节 signed PointL-wire 解码为 SizeL，可负/极值，真实 wire 与快照恢复；既有 toDevice 映射及有限 SVG/Raster 手算像素回归，未证明全映射模式/GDI parity |
| EMR_SETVIEWPORTORGEX | 12 | 16 字节 signed PointL，可负/极值，真实 wire 与快照恢复；既有 toDevice 读取窗口/视口原点，有限 SVG/Raster 映射回归，未完成完整语义审计 |
| EMR_OFFSETCLIPRGN | 26 | 裁剪偏移（16 字节 c[dx,dy]，无界保持无界、空集保持独立空集、有限区域独立快照；int64 范围/预算检查，失败不改状态；定向回归覆盖，状态未审计） |
| EMR_EXCLUDECLIPRECT | 29 | 排除矩形（24 字节半开 [left,right) × [top,bottom)，有限裁剪上按 DIFF 可挖孔或清空；从无界默认执行报告 Unsupported，畸形/超预算按严格或兼容策略且不提交；状态未审计） |
| EMR_INTERSECTCLIPRECT | 30 | 相交矩形（24 字节半开矩形，无界默认可收紧为有限裁剪，已有区域按 AND 规范化，可为显式空；畸形/超预算不提交部分状态，已有 ROP/DIB/路径裁剪回归；状态未审计） |
| EMR_SCALEVIEWPORTEXTEX | 31 | 24 字节四 signed int32 (xNum,xDenom,yNum,yDenom)；零因子先拒绝，固定模式本地 no-op，仅 ISOTROPIC/ANISOTROPIC 按本地向零截断和 signed32 范围处理，任一轴溢出两轴原子不提交；真实 wire/独立变换/SVG 缩放恢复有限回归，未完成完整规范语义审计 |
| EMR_SCALEWINDOWEXTEX | 32 | 24 字节四 signed int32 (xNum,xDenom,yNum,yDenom)；零因子先拒绝，固定模式本地 no-op，仅 ISOTROPIC/ANISOTROPIC 按本地向零截断和 signed32 范围处理，任一轴溢出两轴原子不提交；真实 wire/独立变换/SVG 缩放恢复有限回归，未完成完整规范语义审计 |
| EMR_MOVETOEX | 27 | 16 字节固定头加 PointL；统一 framing 拒绝畸形，严格/兼容恢复不推进 current 或消费 pending path；合法回放更新当前位置，路径内写入 pending move 不绘制，路径外仅置 current；位置变换/完整序列未审计 |
| EMR_LINETO | 54 | 16 字节固定头加 PointL；统一 framing 拒绝畸形，严格/兼容恢复不绘制或改 current；合法回放路径外立即描线、路径内追加 pending line，均更新 current；既有段目标 (31,42) 回调仅有限回归证据，线帽/连接/ROP/裁剪/变换及 GDI 精度未审计 |
| EMR_ANGLEARC | 41 | 角度弧 |
| EMR_ARC | 45 | 弧（仅描边、不改 current；按方向近似采样） |
| EMR_ARCTO | 55 | 弧并更新当前点（End 归一化，路径内/外连线语义已补齐） |
| EMR_CHORD | 46 | 弦形（2026-12-30 起 `inPath` 时经 `appendFigure` 写入 pending path 而不立即绘制、不消费路径） |
| EMR_ELLIPSE | 42 | 24 字节含 Box RectL；统一 framing 原子拒绝畸形，合法回放按画刷/画笔分派 fillEllipse/strokeEllipse；recorder 检查两个相同 Box 回调；2026-12-30 起 `inPath` 时写入 pending path 而不立即绘制；ArcDirection 未接入，椭圆采样/PS_NULL/GDI 像素近似未审计 |
| EMR_PIE | 47 | 饼形（2026-12-30 起 `inPath` 时经 `appendFigure` 写入 pending path 而不立即绘制、不消费路径） |
| EMR_RECTANGLE | 43 | 24 字节含 Box RectL；统一 framing 原子拒绝畸形，合法回放按画刷/画笔分派 fillRect/strokeRect；recorder 检查两个相同 Box 回调；2026-12-30 起 `inPath` 时写入 pending path 而不立即绘制；ArcDirection、PS_NULL 调整、裁剪/变换及精确 GDI 像素未审计 |
| EMR_ROUNDRECT | 44 | 32 字节含 Box RectL 与 Corner SizeL；统一 framing 原子拒绝畸形，合法回放将 Box/Corner 传给 fillRoundRect/strokeRoundRect；recorder 只检查两次 Box 回调，未单独断言 Corner；2026-12-30 起 `inPath` 时写入 pending path；圆角逼近/PS_NULL/ArcDirection/GDI 差分未审计 |
| EMR_BEGINPATH | 59 | 开始路径（仅 8 字节公共头；统一 framing 原子拒绝畸形，合法回归进入 path mode 并重置 pending path、无绘制。重复 BEGINPATH 等前置约束未新增校验；纯 Go Raster 真实 wire 路径序列/独立 oracle 仍为有限直线近似，语义/测试未审计） |
| EMR_ENDPATH | 60 | 结束路径（仅 8 字节公共头；统一 framing 原子拒绝畸形，合法回归置 inPath=false、保留 pending path 与 current、无绘制。ENDPATH 后仍可填充、FILLPATH 消费 pending 的历史证据保留；前置/重复括号约束及语义/测试未审计） |
| EMR_CLOSEFIGURE | 61 | 闭合图形（仅 8 字节公共头；统一 framing 原子拒绝畸形，合法回归调用既有 path.closeFigure，开放两点路径追加 Close 点并保持 inPath/current。显式闭合与未闭合尾的填充/描边差异仍为有限 wire 证据；前置条件/曲环/GDI 未审计） |
| EMR_FILLPATH | 62 | 填充路径（24 字节含 Bounds RectL，仅检查存在不校验数值语义；统一 framing 原子拒绝畸形，合法回归 fillPath 后清 pending/退出 path mode、当前点不变。多环整区 WINDING/ALTERNATE 镂空、图案/ROP/clip、BS_NULL 不填充的历史证据仅 Raster 直线近似；开放轮廓/曲线/变换/Bounds/GDI 未审计） |
| EMR_STROKEANDFILLPATH | 63 | 描边并填充路径（24 字节含 Bounds RectL，仅检查存在不校验数值语义；统一 framing 原子拒绝畸形，合法回归先 fillPath 再 strokePath、保留一次描边/两点路径数据后清 pending/退出 path mode。轴对齐先填后描与 BS_NULL 仅描边的历史证据有限；复杂描边/曲线/变换/Bounds/GDI 未审计） |
| EMR_STROKEPATH | 64 | 描边路径（24 字节含 Bounds RectL，仅检查存在不校验数值语义；统一 framing 原子拒绝畸形，合法回归仅 strokePath、不闭合开放尾、清 pending/退出 path mode。仅描边/未闭合尾/路径外 LINETO 与 ABORTPATH 的历史 wire 证据为 Raster 近似；复杂描边/曲线/变换/Bounds/GDI 未审计） |
| EMR_FLATTENPATH | 65 | 曲线展平（仅 8 字节公共头；统一 framing 原子拒绝畸形；2026-12-30 起 `pathBuffer.polygons()` 支持三次贝塞尔 8 段展平，`playFlattenPath` 结果供后续 `SELECTCLIPPATH`/`FILLPATH` 使用，两点开放直线路径仍为两点且第二点/非路径状态保持。未证明与 GDI 展平精度/洞/变换/上限等价；语义/测试未审计，以 `docs/protocol-coverage.json` 与 `docs/batch_test.md` 为准） |
| EMR_WIDENPATH | 66 | 路径展宽（仅 8 字节公共头；统一 framing 原子拒绝畸形；2026-12-30 起 `playWidenPath` 逐线段生成四边形并置 `widened`，`FILLPATH` 对 widened 路径按非零环绕（Raster 与矢量后端）；默认画笔下两点开放路径得到五点 pending path、`inPath` 保持 false。仍为近似：向零截断、无端帽/连接/斜接/虚线、NULL 笔仍按宽度 1、忽略旋转/剪切法向；语义/测试未审计，以台账与 `docs/batch_test.md` 为准） |
| EMR_SELECTCLIPPATH | 67 | 路径裁剪（校验 12 字节头及 RegionMode；2026-12-30 起不再报 Unsupported：空路径 no-op，非空路径取 `polygons()` 经 `toDevice` 固化为设备空间 `clipPathRegion`，`evenOdd = polyFillMode!=WINDING && !widened`，经 `gdiClipPath` 节点与当前裁剪/元区域按 AND/OR/XOR/DIFF/COPY 组合（无界下 OR/XOR/DIFF 仍报告 Unsupported），不消费当前路径。Raster 以像素中心单采样掩码生效，矢量/RenderBackend 忽略裁剪；台账 `structureStatus` 结构完成，语义/测试仍未审计） |
| EMR_ABORTPATH | 68 | 中止路径（仅 8 字节公共头；统一 framing 拒绝畸形且不消费 pending path/不改 current；合法回放清空 pending、置 `inPath=false` 并清除 `widened`，保留 current (9,2)，无绘制。此前其它路径记录的历史 Raster 证据不单独证明本条，括号前置条件与 GDI 语义/测试仍未审计） |
| EMR_EXTSELECTCLIPRGN | 75 | 扩展裁剪区域（校验大小/段布局/模式；有限 RegionData 按本地严格策略解析并规范化，支持 AND/OR/XOR/DIFF/COPY；从无界默认仅 AND/COPY 得有限区域，其余报告 Unsupported；畸形、尾随或超预算不提交，定向回归覆盖。2026-12-30 起在矩形裁剪/路径表达式上按 RgnCopy 提交矩形节点，空 RgnCopy 清 `clipExpr`/`clip` 但保留旧 `metaSet`/`metaClip`；状态未审计） |
| EMR_FILLRGN | 71 | 填充区域（校验 wire 布局/RegionData/Bounds，按显式实色或 24 位图案画刷经 Raster 裁剪和 ROP2 近似回放；畸形诊断不绘制；状态未审计） |
| EMR_FRAMERGN | 72 | 框架区域（校验布局/Bounds，Raster 对角蚀刻边带、支持显式画刷与当前裁剪/元区域；无常驻 GDI 精确差分；状态未审计） |
| EMR_INVERTRGN | 73 | 反转区域（校验布局/Bounds，Raster 有效裁剪内反转 RGB 并保留 alpha，独立于所选画刷/ROP2；状态未审计） |
| EMR_PAINTRGN | 74 | 绘制区域（校验布局/Bounds，按当前实色/24 位图案画刷、ROP2 与有效裁剪/元区域近似绘制；COPY 不透明；状态未审计） |

### 5.3 多边形、曲线和点记录

| 记录 | 类型 | 主要工作 |
|---|---:|---|
| EMR_POLYBEZIER | 2 | Bezier；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYGON | 3 | 多边形；结构校验/回放/后端证据已登记，新增纯 Go Raster 真实 wire 自交、图案/ROP/clip、空画刷与独立像素 oracle 回归；语义/测试未审计 |
| EMR_POLYLINE | 4 | 折线；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYBEZIERTO | 5 | 延续 Bezier；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYLINETO | 6 | 延续折线；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYPOLYLINE | 7 | 多组折线；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYPOLYGON | 8 | 多组多边形；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYDRAW | 56 | 点类型混合绘制（MOVETO/LINETO/BEZIERTO/CLOSEFIGURE；前批补齐执行语义） |
| EMR_POLYBEZIER16 | 85 | 16-bit Bezier；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYGON16 | 86 | 16-bit 多边形；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYLINE16 | 87 | 16-bit 折线；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYBEZIERTO16 | 88 | 16-bit 延续 Bezier；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYLINETO16 | 89 | 16-bit 延续折线；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYPOLYLINE16 | 90 | 16-bit 多组折线；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYPOLYGON16 | 91 | 16-bit 多组多边形；结构校验/回放/后端证据已登记，语义/测试未审计 |
| EMR_POLYDRAW16 | 92 | 16-bit 混合绘制（前批补齐执行语义） |
| EMR_SETPIXELV | 15 | 单像素（20 字节含 PointL 与 ColorRef；统一 framing 原子拒绝畸形，非零 ColorRef.Reserved 在坐标转换/绘制前严格定位或被兼容 handler 诊断跳过，拒绝不改 DC、恢复后合法像素可绘制；recorder 仅验证单像素回调，精确坐标变换/裁剪/GDI 精度/alpha 与完整语义/测试未审计） |
| EMR_EXTFLOODFILL | 53 | 洪泛填充（仅 Raster 四邻接近似；模式校验/Diag/Unsupported 可观测；其他后端未实现） |

**多几何族本批证据与边界：** 上述 14 条记录（POLYBEZIER/POLYGON/POLYLINE、POLYBEZIERTO/POLYLINETO、POLYPOLYLINE/POLYPOLYGON 及对应 16-bit 变体）现已补齐固定头、Count/PolyCount 与数组边界、整数溢出及 MaxPoints 校验；严格模式失败返回带记录定位的 `ParseError` 且不产生绘制，兼容模式对畸形记录生成诊断并跳过。合法流支持 32/16-bit、相对/累计坐标与负的 16-bit 坐标、开放折线、多边形画刷填充/画笔闭合环、多组独立绘制和未引用尾点不绘制；Path 记录回放及 `RasterDevice` 的填充模式/像素近似已有定向测试。**边界：** 多组校验采用 GDI 每组至少两点的策略，与 MS-EMF 多组记录措辞的差异仍待逐章审计；32-bit `POLYBEZIERTO` 的非完整三控制点尾部按规范裁剪且不推进当前位置。Bezier 展平、像素舍入和抗锯齿属于实现近似，尚未与精确 GDI/亚像素行为做差分；本条目不把自测或 Go 语句覆盖率当作语义/测试完成的独立审计。

**固定几何、像素与路径 framing 的本批证据与边界：** 上述 15 条记录共用 `records_play_geom.go` 的固定字段与声明长度校验：严格模式对畸形返回带定位的 `ParseError` 且不绘制或提交状态；兼容 handler 定位诊断后跳过，保留 DC/pending path 以便后续合法记录继续，允许对齐的声明 padding 并忽略声明范围外字节。`EMR_SETPIXELV` 另外要求 `ColorRef.Reserved == 0`。`geom_path_records_test.go` 覆盖合法直接回放和真实 wire、畸形头/截断/padding/恢复、不支持或未知固定几何记录的防御拒绝（严格定位、兼容诊断、均无副作用）及 `Reserved` 的原子拒绝；真实 wire 的严格 scanner 可先于 handler 拒绝基本坏头，非严格 scanner 对这类坏头可静默停止（不等同于 handler 诊断）。`EMR_ELLIPSE`/`EMR_RECTANGLE`/`EMR_ROUNDRECT` 的 recorder 断言仅验证框回调，不区分填充/描边类型或单独检查 Corner；`Bounds` 仅检查字段存在；路径合法回放沿用既有直线/算法，不用有限回归证明曲线展平、圆角近似、复杂描边、变换或 GDI 精确一致。本批只将结构状态标为“结构完成”，语义/测试仍全部“未审计”。

**对象表四条记录的本批证据与边界：** `records_play_objects.go` 将 `EMR_CREATEBRUSHINDIRECT`/`EMR_CREATEPEN`/`EMR_SELECTOBJECT`/`EMR_DELETEOBJECT` 接入真实 `EMR` 回放路径，按本地固定长度政策校验 24/28/12 字节。严格模式对畸形 framing 或字段约束返回带记录定位的 `ParseError`（`ErrInvalidEMF`/`ErrTruncated`），不提交对象表、选择或绘制；兼容 handler 写定位诊断并跳过且保留旧状态。`object_table_records_test.go` 覆盖字段/句柄/容量矩阵及直接调用，`object_table_wire_test.go` 覆盖合法完整 wire、严格原子拒绝、兼容恢复、Unsupported 策略与容量。`MaxObjects` 在字段校验后执行：严格资源失败为定位的 `ErrResourceLimit`，兼容为静默本地拒绝。`CREATEPEN` 取 `Width.x`、忽略 `y`，几何宽保存为原始 u32 的 double；`CREATEBRUSHINDIRECT` 的 hatch 只保留字段，后端按前景 RGB 近似，不创建实体图案。合法创建不隐式选中；同句柄替换后，原本选中的旧对象身份保持不变，显式重选才切换；删除当前选中画刷/画笔回退本地白刷/黑笔，未选中删除不改选择；缺失或重复普通删除沿用本地无害 no-op，不作规范错误分类承诺。`SELECTOBJECT` 禁止 0/无效 stock，未实现合法 stock 按策略可观测；缺失普通句柄严格拒绝或兼容诊断。`TestObjectTableRenderEvidence` 使用严格 `Play` 和 `NewRenderBackend` 的 `renderProbe` 检查矩形 fill/stroke 回调：创建前默认白/黑、创建后未选仍用旧对象、显式选择、同句柄替换后未重选仍用旧对象、重选后新绿刷/黄虚线几何笔、删选中对象回默认，以及 `BS_NULL`/`PS_NULL` 分别抑制填充/描边。此为有限后端近似和本地对象模型证据，不核实 SVG/Raster 像素、Windows GDI 差分、复杂变换/精度、完整线型/端帽/连接/相位语义、图案/纹理、非矩形消费者或完整句柄生命周期。仅四条结构状态标为“结构完成”，语义/测试仍为“未审计”。

**ColorAdjustment / EXTFLOODFILL 本批证据与边界：** `EMR_SETCOLORADJUSTMENT` 现有证据仅为固定 32 字节记录的严格/兼容校验、12 个字段原样解码（含 int16 符号）、非法尺寸/尾随字节不覆盖旧值，以及 `SaveDC`/`RestoreDC` 保存恢复；负片、对数、gamma、黑/白参考、对比度/亮度/色彩/色调数学，`STRETCH_HALFTONE` 下的 `EMR_STRETCHBLT`/`EMR_STRETCHDIBITS` 集成，以及 `EMR_DELETEOBJECT` 生命周期联动均未实现，不将枚举登记当作颜色处理完成。`EMR_EXTFLOODFILL` 已按 §2.3.5.6 字段布局实现最少 24 字节校验和 FloodFillMode 0/1 校验，严格/兼容模式对非法记录返回错误或诊断且不绘制，非 Raster 后端经 `UnsupportedPolicy` 可观测且不误调用 `drawPixel`。只有 Raster 后端提供基于填充前图像发现区域的四邻接近似填充：使用当前画刷/图案（含 alpha）、ROP2、映射与裁剪，保留 DC 状态；定向用例及随机 800 组小网格与测试内独立 BFS oracle 对照，不等同于 Windows GDI 精确行为、抗锯齿或完整规范审计。实际接受额外尾随字节，完整尾随/对齐规则仍待复核；三域及上述两条记录仍保守保留“未审计”。

### 5.4 画笔、画刷、字体、调色板对象

| 记录 | 类型 | 主要工作 |
|---|---:|---|
| EMR_SELECTOBJECT | 37 | 有限对象表选择：12 字节固定 framing，禁止 0；0..8、0xD、0x12/0x13 的 stock 本地映射，未实现合法 stock 按 Unsupported 策略可观测；普通缺失句柄严格拒绝/兼容诊断，已有但不可选类别报告 Unsupported；不隐式选择创建对象，显式选择才改变矩形消费；仅结构完成，完整 stock/错误分类/生命周期未审计 |
| EMR_CREATEPEN | 38 | 有限本地画笔创建：28 字节固定 framing、LogPen 字段校验、只取 Width.x 并忽略 y，几何宽保留原始 u32 数值，扩展字段留零；创建不隐式选中，容量在字段校验后执行；真实 wire 仅验证矩形后端有限 RGB/宽/线型与近似端帽/连接；仅结构完成，完整样式/精度/非矩形消费者未审计 |
| EMR_CREATEBRUSHINDIRECT | 39 | 有限本地画刷创建：24 字节固定 framing、LogBrushEx 字段校验，支持 BS_SOLID/BS_HATCHED/BS_NULL 的本地模型；保留 hatch 字段但后端仅近似前景 RGB，不创建图案；创建不隐式选中；仅结构完成，图案/纹理及完整语义未审计 |
| EMR_DELETEOBJECT | 40 | 12 字节固定 framing，拒绝 0 与 stock 句柄；普通删除按本地对象身份匹配，删除当前选中的画刷/画笔恢复本地默认，未选中对象删除不影响选择；缺失/重复普通删除沿用本地无害 no-op 政策；矩形消费证据有限；仅结构完成，完整 GDI 生命周期/规范错误分类未审计 |
| EMR_SELECTPALETTE | 48 | 选择调色板：12 字节严格/兼容校验，仅保存选择状态；DEFAULT_PALETTE 为本地 256 项替代，无绘制消费者 |
| EMR_CREATEPALETTE | 49 | 创建调色板：校验 LogPalette/Count/Reserved-BGR，仅对象状态，不执行设备映射 |
| EMR_SETPALETTEENTRIES | 50 | 设置调色板项：按 wire Blue/Green/Red 解码，校验后本地修改；零条不改、越界增长/透明补项为本地政策 |
| EMR_RESIZEPALETTE | 51 | 调整调色板大小：1..0x400，缩保留前缀/扩补不透明白为本地政策 |
| EMR_REALIZEPALETTE | 52 | 实现调色板：有限本地固定 8 字节 framing（声明 Size 对齐/最小值/实有边界），严格定位拒绝不提交，兼容定位诊断跳过且无状态修改；有效 framing 后设备调色板映射未实现，按 UnsupportedPolicy Fail/Warn/Ignored 明示，非规范 no-op；仅结构完成，语义/测试未审计 |
| EMR_EXTCREATEFONTINDIRECTW | 82 | 创建字体（已解析全字段；渲染使用 height/face/weight/italic） |


| EMR_CREATEMONOBRUSH | 93 | 单色位图画刷 |
| EMR_CREATEDIBPATTERNBRUSHPT | 94 | DIB 图案画刷 |
| EMR_EXTCREATEPEN | 95 | 扩展画笔；部分解析/回放：校验 LogPenEx 字段、entries/DIB 区间与样式关系，几何/cosmetic 笔宽及 USERSTYLE 进入 DC/SVG，Raster 实线近似；纹理仅保存未绘制，完整规范审计未完成 |

**调色板与对象图有限证据（三状态均为“未审计”）**：`CREATEPALETTE` / `SETPALETTEENTRIES` / `RESIZEPALETTE` / `SELECTPALETTE` 仅有有限对象、选择与内部修改；真实 wire 定向回归验证 `SAVEDC` / `RESTOREDC` 的嵌套独立克隆、选中删除后的恢复及本地默认替代。未证明设备调色板映射、索引颜色输出、完整 GDI 句柄寿命、规范补项策略或上述记录的完整结构/语义/测试审计。本批与上批调色板效果同类的 11 条 escape/OpenGL/像素格式/UFI/ICM/颜色匹配记录不由本节对象表实现（其生产 handler 在 `records_play_escape.go`，行见 §5.1），但也遵循同一原则：畸形 framing 严格定位拒绝、兼容 handler 诊断后跳过，合法 framing 按 `UnsupportedPolicy` 明示未实现且不改 DC/对象表/调色板/快照/栈，不是规范 no-op；台账仅登记结构完成，语义/测试未审计。`REALIZEPALETTE` 与 `COLORCORRECTPALETTE` 现仅增加有限本地固定 8/24 字节 framing 与严格/兼容拒绝政策：畸形记录不修改状态；有效 framing 后设备映射/WCS 校正仍未实现，按 `UnsupportedPolicy` 明示且不改调色板、DC 或快照，不是规范 no-op。两者在台账仅保守登记“结构完成”，语义/测试仍未审计；`nReserved` 为未定义且未使用的字段。颜色空间记录只宽松登记空 data 对象身份/选择字段，不代表 LogColorSpace/W、WCS 或 ICC profile。

### 5.5 位图、传输、混合和渐变

| 记录 | 类型 | 主要工作 |
|---|---:|---|
| EMR_BITBLT | 76 | BitBlt/ROP |
| EMR_STRETCHBLT | 77 | StretchBlt |
| EMR_MASKBLT | 78 | MaskBlt |
| EMR_PLGBLT | 79 | PlgBlt |
| EMR_SETDIBITSTODEVICE | 80 | DIB 到设备 |
| EMR_STRETCHDIBITS | 81 | 拉伸 DIB |
| EMR_ALPHABLEND | 114 | AlphaBlend |
| EMR_TRANSPARENTBLT | 116 | TransparentBlt |
| EMR_GRADIENTFILL | 118 | 渐变填充 |

### 5.6 文本记录

| 记录 | 类型 | 主要工作 |
|---|---:|---|
| EMR_EXTTEXTOUTA | 83 | ANSI 扩展文本（已实现；ANSI 按单字节直通，未做代码页转换） |
| EMR_EXTTEXTOUTW | 84 | Unicode 扩展文本（已实现 UTF-16 解码、间距/对齐/裁剪） |
| EMR_POLYTEXTOUTA | 96 | 多段 ANSI 文本（已实现） |
| EMR_POLYTEXTOUTW | 97 | 多段 Unicode 文本（已实现） |
| EMR_SMALLTEXTOUT | 108 | 紧凑文本输出（已实现 ETO_SMALL_CHARS 与可选矩形） |

> 每条记录的处理状态、测试链接和规范章节由 P0 的覆盖数据文件持续维护；本节名称清单不能替代逐字段审计。若规范版本存在新增类型，必须同步更新本矩阵。

## 6. EMF+ 覆盖矩阵（独立维护）

EMF+ 记录承载于 EMR_COMMENT，但它们不是 EMR RecordType 的同一枚举。P7 必须从 MS-EMFPLUS 规范枚举导出独立矩阵，至少覆盖：

- 控制与状态：Header、EndOfFile、GetDC、Comment、MultiFormatStart/Section、Save、Restore、BeginContainer、BeginContainerNoParams、EndContainer。
- 变换与页面状态：Set/Reset/MultiplyWorldTransform、Translate/Scale/RotateWorldTransform、SetPageTransform、SetRenderingOrigin、SetCompositingMode/Quality、SetInterpolationMode、SetPixelOffsetMode、SetTextRenderingHint、SetAntiAliasMode、SetClipRect/Path/Region、OffsetClip。
- 对象与资源：Object、ContinuedObject、各类 Brush/Pen/Path/Region/Image/Font/StringFormat/ImageAttributes/CustomLineCap 等对象数据及 continuation。
- 图元与填充：Clear、FillRects、DrawRects、FillPolygon、DrawLines、FillEllipse、DrawEllipse、FillPie、DrawPie、DrawArc、DrawBezier、DrawBeziers、DrawCurve、DrawClosedCurve、FillClosedCurve。
- 路径/区域：FillPath、DrawPath、FillRegion。
- 图像：DrawImage、DrawImagePoints、图像属性、源/目标矩形、单位、像素格式和压缩图像数据。
- 文本：DrawString、DrawDriverString、StringFormat、字体对象、字形索引和文本渲染提示。
- 兼容与扩展：未知记录、保留位、版本、压缩、记录大小和 EMF dual 模式协调。

对象数据的子类型/字段审计需独立于 RecordType 矩阵追踪。本批对 BrushData 的按类型有效位、互斥可选数据、WrapMode、FocusScale 及 TextureBrush 的变换数据进行校验；PenData 校验 Type、已定义 flags 与 UnitType。该批次不代表 Brush/Pen 所有绘制语义或 Pen 可选枚举值已完成。

后续 PenData 枚举审计已按规范枚举拒绝未定义的 LineCapType、LineJoinType、LineStyle、DashedLineCapType 与 PenAlignment 数值；[CompoundLineData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/9b1387ba-6008-435b-9d13-878323083130) 已验证数组严格递增且值在闭区间 [0,1]。当前规范结构页未规定 MiterLimit、DashOffset 或 DashedLineData 数组的额外数值范围，因此未添加推测性限制。

渐变 Brush 的 PresetColors 位置已校验在 [0,1]；BlendFactors 必须至少含两个位置、首值为 0、末值为 1，位置与因子均限制在 [0,1]。规范对位置递增使用“generally”而非 MUST，因此不强加严格单调约束。

TextureBrush、LinearGradient 与 PathGradient 回放现已覆盖 Tile、TileFlipX、TileFlipY、TileFlipXY 和 Clamp 的采样；PathGradient 依据边界包围范围平铺/翻转，并沿中心到边界的射线插值多色 SurroundingColor。FocusScale、GammaCorrected、复杂/非凸边界及规范实现差分仍未完成，不能据此认定渐变画刷语义完整。

具体 RecordType 名称和编号必须以锁定的 MS-EMFPLUS 版本导出的正式枚举为准；不得把上面分类清单当作完整枚举。

## 7. 测试与质量体系

### 7.1 测试层级

1. **结构单测**：每种记录的最小合法数据、典型数据、可变字段和每个边界。
2. **语义单测**：DC 状态、对象、图元、文本、位图、色彩和 EMF+ 对象行为。
3. **序列测试**：多记录组合、状态继承、对象生命周期、裁剪/变换和双流交互。
4. **Golden tests**：规范样例及真实文件的 SVG/栅格结果。
5. **Differential tests**：与 Windows GDI 或其他独立实现比较；差异必须分类并留档。
6. **Fuzz tests**：头、记录、DIB、Comment、文本、EMF+ 和整文件流。
7. **Integration tests**：独立 module 消费者和宿主项目迁移。
8. **Cross-platform tests**：Windows/Linux/macOS 构建与输出确定性。

### 7.2 CI 必备门禁

- `gofmt`、`go vet`、`go test ./...`。
- Linux、Windows、macOS 构建矩阵。
- 记录矩阵一致性检查（新增常量必须登记）。
- 覆盖统计按结构/语义/测试三个维度报告。
- Fuzz corpus 回归和资源上限测试。
- Golden image 差异报告。
- 独立临时 module 消费测试。
- 依赖审计，禁止核心包引入宿主私有依赖或平台限定必要依赖。

### 7.3 测试数据管理

每个 fixture 记录：
- 来源 URL/仓库/生成方式及许可；
- 对应规范章节和记录序列；
- 预期解析状态、对象状态或绘制输出；
- 字体、DPI、色彩空间、渲染后端和平台环境；
- golden 更新原因和审阅者。

不得把来源不明或许可不清的样本直接纳入公开测试集。

## 8. 里程碑、优先级和推进顺序

| 里程碑 | 交付物 | 完成条件 |
|---|---|---|
| M0 | 规范基线 + 全记录矩阵 + CI 门禁 | 全枚举登记、状态可追踪 |
| M1 | 安全解析器和严格记录流 | 畸形文件可定位失败，合法样本完整遍历 |
| M2 | 完整 DC/对象/坐标状态 | 状态记录和对象生命周期测试通过 |
| M3 | 几何/路径/区域 | 所有几何与裁剪记录逐项通过 |
| M4 | DIB/ROP/位图合成 | 全部位图记录与 ROP 测试通过 |
| M5 | 文本与字体 | 文本记录和布局测试通过 |
| M6 | 调色板/色彩/设备扩展 | 剩余 EMR 记录有明确语义和测试 |
| M7 | EMF+ | EMF+ 枚举、对象、记录和 dual 模式测试通过 |
| M8 | 独立 API/渲染器 | 独立消费者可安装、编译、渲染 |
| M9 | 符合性验收 | 两套规范矩阵 100% 且全部发布门禁通过 |

**优先级规则：**
1. 先修复会导致合法文件解析错误、畸形文件假成功或状态污染的问题。
2. 其次完成影响面广的 DC、对象、坐标、裁剪、文本和位图基础语义。
3. 再完成高级色彩、设备扩展和 EMF+。
4. 架构独立化与功能开发并行推进，但不能以重构为由停止协议覆盖。
5. 每个开发批次必须包含实现、测试、覆盖矩阵更新和文档更新；不接受只新增常量或只增加空 case。

## 9. 每项功能的 Definition of Done

一个记录/功能只有全部满足以下条件才可标记完成：

- [ ] 已核对锁定规范版本和章节。
- [ ] 固定字段、可变字段、偏移/长度、对齐、保留位已解析或校验。
- [ ] 状态副作用和绘图副作用与规范一致。
- [ ] 非法输入有稳定错误，不 panic、不静默忽略。
- [ ] 最小合法、典型合法、边界和非法测试齐全。
- [ ] 至少一个记录序列/组合测试覆盖交互影响。
- [ ] 若有绘制效果，提供 SVG/栅格 golden 或差分测试。
- [x] 资源限制、性能和跨平台行为已评估。
- [ ] 覆盖矩阵的实现、测试和状态链接已更新。
- [ ] 代码 review 确认没有近似行为冒充完整语义。

## 10. 风险与应对

| 风险 | 影响 | 应对 |
|---|---|---|
| 规范边界复杂、记录互相影响 | 单记录正确但组合错误 | 状态机和序列测试优先 |
| GDI 语义与 SVG/栅格模型不一致 | 不同后端输出偏差 | display list 保留合成/裁剪/变换语义 |
| 字体环境不一致 | 文本 golden 不稳定 | 固定字体包、抽离度量接口、差异分类 |
| ROP/Alpha/ICM 难以精确映射 | 图像输出错误 | 独立像素级测试和差分 oracle |
| EMF+ 规模大 | 进度被 EMF+ 长期拖延 | 独立矩阵、对象模型和里程碑 |
| 兼容旧 API 的成本 | 主项目迁移风险 | 兼容包装层和弃用周期 |
| 恶意文件导致资源耗尽 | 安全风险 | 统一 Limits、整数安全、fuzz 和解压上限 |
| 平台 GDI 结果不可移植 | 形成隐藏平台依赖 | GDI 仅作 oracle，核心纯 Go |

## 11. 进度记录模板

每次完成一个批次，在此追加记录：

| 日期 | 阶段/范围 | 完成内容 | 测试证据 | Commit | 未完成/风险 |
|---|---|---|---|---|---|
| 2026-12-26 | 规划基线 | 建立完整开发路线图和验收定义 | 待后续开发验证 | 待提交 | P0 规范逐条核对尚未开始 |
| 2026-12-29 | P0：EMF/EMF+ RecordType 基线 | 依据 MS-EMF 18.0 与 MS-EMFPLUS 20.0（均为 2024-04-23 发布版），测试 EMR 的 119 项枚举及 EMF+ 0x4001..0x403A 的 58 项名称表，防止清单遗漏；对象类型/字段/语义台账仍待核对 | `go test ./... -run '^(TestRecordNames|TestEMFPlusHelpers)$' -count=1` PASS | 待提交 | 未完成两份规范勘误审计及逐项记录结构、语义和测试链接 |
| 2026-12-29 | P0：MS-EMFPLUS ObjectType 基线 | 对照 MS-EMFPLUS 20.0 §2.1.1.21 登记 ObjectType 0..9，验证 Invalid 不可实例化、Brush 至 CustomLineCap 九类对象均有解析测试 | `go test ./... -run '^(TestEMFPlusObjectTypeEnumeration|TestParsePlusObjectDispatch)$' -count=1` PASS | 待提交 | 对象子类型、字段约束及语义仍需逐项台账化 |
| 2026-12-29 | P0：EMF+ 类型子枚举与位域基线 | 为 BrushType、CombineMode、UnitType、RegionNodeDataType、PathPointType、SmoothingMode、CompositingMode、LineCap/Join、PixelFormat，以及 BrushData、PenData、记录/路径标志位建立明示数值回归测试 | `go test ./... -run '^TestEMFPlusTypeEnumerations$' -count=1` PASS | 待提交 | 枚举合法性约束、字段语义与勘误仍需逐项审计 |
| 2026-12-29 | P0：EMF+ BitmapDataType 语义纠正 | 对照 [MS-EMFPLUS 20.0 §2.1.1.2](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/75788808-426f-48b6-8a9d-3fc41fec3963)，修正压缩位图类型值 2→1；显式接受 Pixel=0/Compressed=1，拒绝未定义值并修正回归夹具 | `go test ./... -run '^(TestParsePlusImageBitmap|TestCoverageFillPlusObjects|TestEMFPlusTypeEnumerations)$' -count=1` PASS | 待提交 | 其他 EMF+ 对象字段和数据子类型仍需逐项规范审计 |
| 2026-12-29 | P0：EMF+ Image/Bitmap/Metafile 子类型与字段约束 | 对照 [ImageDataType](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/0eefa442-7d98-449f-b1a6-ad40575e3f25)、[MetafileDataType](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/f9878a20-51f1-4ac7-ab68-8fd119521dcc)、[EmfPlusBitmap](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/112a5e2c-6bb3-4daf-8ee3-0f3d3984410f) 与 [EmfPlusBitmapData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/c236db12-fc5d-4e5b-8266-0468881cd940)：拒绝非法 metafile 类型/PaletteStyle 位，压缩图像忽略未定义头字段并施加解码尺寸/字节限制，校验像素 stride 对齐与行长 | `go test ./... -run '^(TestParsePlusImageBitmap|TestDecodePlusBitmapFormats|TestCoverageFillPlusObjects|TestEMFPlusTypeEnumerations)$' -count=1` PASS | 待提交 | 真实 EMF+ 图片样本及调色板样式语义/勘误仍需进一步验收 |
| 2026-12-28 | P0/P1/P8/P9：质量门禁与安全加固 | 移除 `penpilot/render` 依赖（纯 Go 独立渲染后端）；语句覆盖率 100%；29 个性能基准；4 个 fuzz 目标与回归语料；新增 `.github/workflows/ci.yml`（vet/build/test/fuzz corpus/race/coverage + 跨平台矩阵 + 短时 fuzz）；修复 fuzz 发现的两个真实缺陷：`ellipseArc`/`playAngleArc`/`sampleArcPoints` 弧段数溢出 panic（新增 `arcSteps` 与 `maxArcSegs` 夹紧）、`decodeEMFString` 按声明长度巨额分配导致的 OOM（增加偏移/长度校验与宽度夹紧）；像素循环区间夹紧（`clampLoop`）与 `plotTriangle` 坐标夹紧 | `go test -coverprofile=... .` 100.0% 未覆盖块 0；`go test -race -count=1 .` PASS；`go test -run "NONE" -bench "." -benchmem` 29/29 PASS；`go test -run "Fuzz" -count=1 .` PASS；4 个 fuzz 目标长时间运行无 panic/挂起；`go vet`/`go build`/`GOOS=linux,darwin go build` PASS；`go list -deps` 无外部依赖 | 待提交 | 规范逐条章节核对、真实文件批量回归与 Windows GDI 差分 oracle 待后续批次 |
| 2026-12-29 | P1：EMR_HEADER/EMR_EOF 严格结构校验 | 按 MS-EMF Figure 3 重写 `readHeader`（`HeaderSize` 判定、Header/HeaderExtension1/2 全字段、描述与像素格式偏移关系）；新增 `validateHeader` 严格校验（Version/Reserved/bOpenGL/像素格式/描述/Handles 上限）；`scanRecords` 增加重复 EMR_HEADER 拒绝、EMR_EOF 内部 `SizeLast`/palette 偏移与长度/与头部 `nPalEntries` 一致性校验、严格模式下 `nBytes`/`nRecords` 与记录流一致；修正 EOF 测试夹具 | `go test -count=1 -coverprofile=... .` 100.0%（未覆盖块 0）；`go test -race ./...` PASS；`go vet`/`go build` PASS；`FuzzIsEMFAndValidate` 15s 无 panic | 待提交 | Bounds/Frame/Device/Millimeters/Micrometers 字段间一致性、可变数组重叠/别名与资源上限全面检查待后续批次 |
| 2026-12-29 | P1：EMR_HEADER 可变字段区间校验 | `validateHeader` 拒绝描述字符串与像素格式描述符区间重叠；测试覆盖重叠拒绝及相邻区间合法 | `go test ./... -count=1` PASS | 待提交 | 其他记录的可变字段区间重叠/别名检查仍待完成 |
| 2026-12-29 | P1：DIB 图案画刷数据区间校验 | 对 `EMR_CREATEDIBPATTERNBRUSHPT` 和 `EMR_CREATEMONOBRUSH` 验证 DIB header/bits 偏移、长度、对齐、记录边界及相互重叠；覆盖两种记录的合法分离和非法区间 | `go test ./... -count=1` PASS | 待提交 | 其他 DIB/位图记录和注释中的可变区间仍待审计 |
| 2026-12-29 | P1：EMR_EXTCREATEPEN 可变字段校验 | 校验 LogPenEx 固定字段、`NumStyleEntries` 数组长度及可选 DIB header/bits 区间，避免数组截断和字段相互覆盖 | `go test ./... -count=1 -cover` 100.0%；`go vet ./...` PASS | 待提交 | 用户样式线型的绘制语义及其他位图记录仍待实现/审计 |
| 2026-12-29 | P5：文本、字体与字符布局 | 重写 `playExtCreateFont` 全字段解析；新增 `text_layout.go`（`textGlyphOffsets`/`textAdvanceSum`/`textLogicalToDeviceDelta`）；重写 `playExtTextOut`/`playPolyTextOut`/`playSmallTextOut`/`readEmrText`/`drawTextRecord`（ETO_OPAQUE/CLIPPED/GLYPH_INDEX/RTLREADING/PDY、TA 对齐、TA_UPDATECP、`MaxStringLen` 资源限制）；`raster.go`/`device_render.go` 的 `drawText` 支持对齐、裁剪矩形与逐字符间距绘制；新增 `text_records_test.go`、`coverage_fill_test.go`、`text_layout.go` | `go test ./... -count=1 -coverprofile=cover_final.out` 100.0%（未覆盖块 0）；`go test -run TestCoverageFill -v .` PASS；`go vet ./...` PASS | 待提交 | 字体映射器/代码页转换、underline/strikeout、escapement/orientation 旋转、ETO_GLYPH_INDEX 字形绘制、SVG 后端逐字符文本尚未实现；SVG `drawStringSpaced` 与栅格默认步进缩放策略存在差异 |
| 2026-12-29 | P0/P7：EMF+ Brush/Pen 字段约束 | 对照 MS-EMFPLUS 20.0 BrushData/PenData 结构、[PenData Flags](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/ffbb5332-4e04-4bca-9161-30217b0ec164) 与 [WrapMode](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/79d01e4a-6a59-4464-bd8c-2d3fe26df5bc)：校验 Texture/PathGradient/LinearGradient 按类型允许的 BrushData flags、预设颜色与 BlendFactors 互斥、WrapMode 0..4、FocusScale 严格范围；修正 TextureBrush 在 `Transform|DoNotTransform` 时仍需读取矩阵，并在回放时遵守 DoNotTransform；拒绝非零 Pen Type、未定义 PenData flags 和非法 UnitType | 定向 Brush/Pen 测试 PASS；`go test ./... -count=1 -cover` 100.0%；`go vet ./...` PASS；`git diff --check` PASS | 本次提交 | Pen 可选枚举值、Gamma 与其他对象绘制语义仍需逐条规范审计；本批不构成协议 100% |
| 2026-12-29 | P0/P7：EMF+ Pen 可选枚举字段约束 | 对照 [LineCapType](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/1b87da0b-bfd6-458a-805e-d99d6eb3b16b)、[LineJoinType](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/2ac2f9f4-56e4-4cfb-96dd-169229bc4517)、[LineStyle](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/3435a9d6-b0ba-4c73-bfd2-e7dbe6e7e9de)、[DashedLineCapType](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/411e7bbe-5513-40d1-b167-c8e08ab4d946)、[PenAlignment](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/22cd03cb-3602-4f0c-b5ef-777348a7ddf6) 与 [EmfPlusPenOptionalData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/5ef071f3-f503-4f16-b027-7c4bcf2d1d81)：对每个已设置的可选字段验证数值属于规范枚举，并覆盖各枚举合法值及无效邻接值 | `go test ./... -run '^TestParsePlusPenFull$' -count=1` PASS；`go test ./... -count=1 -cover` 100.0%；`go vet ./...` PASS；`git diff --check` PASS | 本次提交 | MiterLimit、DashOffset、dash/compound 数组数值约束和 Pen 绘制语义尚待审计 |
| 2026-12-29 | P0/P7：EMF+ CompoundLineData 数值约束 | 对照 [EmfPlusCompoundLineData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/9b1387ba-6008-435b-9d13-878323083130)：拒绝非递增、重复、超出 [0,1] 及非有限值；修正公共测试夹具为合法规范值。Dash/Miter 数值未发现明确 MUST 限制，不凭经验加拒绝条件 | `go test ./... -run '^TestParsePlusPenFull$' -count=1` PASS；`go test ./... -count=1 -cover` 100.0%；`go vet ./...` PASS；`git diff --check` PASS | 本次提交 | MiterLimit、DashOffset 与 dashed line 长度的行为/绘制语义仍待测试 |
| 2026-12-29 | P0/P7：EMF+ 渐变 Brush 混合数组约束 | 对照 [BlendColors](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/bab3d8e7-cc3c-44a4-a6be-2b4b88ab389c)、[BlendFactors](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/c8a8d3db-09ed-4b79-b7b4-f2c502df1869)、[LinearGradientBrushData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/55bba6b0-bb57-4545-93f1-4c64f02b0a80) 与 [PathGradientBrushData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/cfe9439a-f2b6-4663-9032-67ce8feea5aa)：拒绝范围外/非有限位置与因子、BlendFactors 少于两个位置或缺失 0/1 端点；不把“generally increasing”过度收紧为必须单调 | 定向渐变对象测试 PASS；`go test ./... -count=1 -cover` 100.0%；`go vet ./...` PASS；`git diff --check` PASS | 本次提交 | Gamma 标志的输入/输出语义与渐变绘制算法仍需验证 |
| 2026-12-29 | P7：TextureBrush WrapMode 回放 | 对照 [WrapMode Enumeration](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/79d01e4a-6a59-4464-bd8c-2d3fe26df5bc)，实现纹理平铺、水平/垂直/双向翻转平铺和边界夹取；校验负坐标 tile parity 和 tile 边界像素 | `go test ./... -run '^TestPlusBrushColorAtKinds$' -count=1` PASS；`go test ./... -count=1 -cover` 100.0%；`go vet ./...` PASS；`git diff --check` PASS | 本次提交 | 渐变画刷的几何采样、FocusScale/Gamma 与规范样例对照仍待完成 |
| 2026-12-29 | P7：LinearGradient WrapMode 回放 | 按矩形坐标分别处理 Tile、TileFlipX、TileFlipY、TileFlipXY、Clamp，计算平铺/镜像后的对角渐变采样位置；增加水平、垂直、双轴和负坐标回归 | `go test ./... -run '^(TestPlusLinearGradientAt|TestPlusLinearGradientWrapModes)$' -count=1` PASS；`go test ./... -count=1 -cover` 100.0%；`go vet ./...` PASS；`git diff --check` PASS | 本次提交 | PathGradient 几何采样与规范样例对照仍待完成 |
| 2026-12-29 | P7：PathGradient 边界采样与 WrapMode | 对照 [PathGradientBrushData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/cfe9439a-f2b6-4663-9032-67ce8feea5aa)、[PathGradientBrushOptionalData](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/0008fc6a-b678-41a6-ab99-9be99fc14092) 和 [WrapMode](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/79d01e4a-6a59-4464-bd8c-2d3fe26df5bc)：应用画刷矩阵逆变换，以中心点到边界的射线求采样比例，按周界位置插值 SurroundingColor，支持 PresetColors/BlendFactors alpha 混合，并覆盖 Tile、四向翻转和 Clamp 的边界/外部采样 | 定向路径渐变测试 PASS；`go test ./... -count=1 -cover` 99.9%；`go vet ./...` PASS；`git diff --check` PASS | FocusScale/GammaCorrected 的渲染语义及复杂/非凸路径与规范实现对照仍待审计；本批不代表路径渐变全部语义完成 |
| 2026-12-29 | P3：EMR_POLYDRAW/EMR_POLYDRAW16 | 实现 MOVETO/LINETO 和三点 BEZIERTO 分组；组合为单次临时路径描边；处理 PT_CLOSEFIGURE、当前位置及 16-bit/32-bit 记录；严格模式拒绝非法点类型/不完整 Bezier 组，兼容模式生成诊断；栅格路径补齐闭合边 | `go test ./... -run '^(TestPlayPolyDraw|TestPathBuffer|TestRenderBackendPaths)$' -count=1` PASS；`go test ./... -count=1 -cover` PASS（语句覆盖率 99.9%，非协议覆盖率）；`go vet ./...` PASS | 9489f01 | 其他几何、路径、裁剪及笔刷语义仍需逐族审计；机器清单只覆盖首批三类，不能报告协议百分比 |
| 2026-12-29 | P0/N1-A：协议覆盖清单首批与常量对账门禁 | 新增 JSON 清单，登记 119 项 EMR、58 项 EMF+ 记录和 10 项 EMF+ 对象类型，所有结构/语义/测试状态明确标为“未审计”；Go AST 校验源码常量与清单双向一致、数值唯一，验证规范基线、状态晋级、链接文件及测试函数；`go test -run '^TestProtocolCoverageLedger$' -v` 输出分项计数 | `go test ./... -count=1 -cover` PASS（语句覆盖率 99.9%）；`go test ./... -race -count=1` PASS；`go vet ./...` PASS；定向清单测试 PASS，三类统计分别为 0/119、0/58、0/10 已审计 | 待提交 | N1-A 仍未完成：EMF+ 对象数据子类型、枚举/标志位未登记，清单 `inventoryComplete=false`，当前不报告协议百分比 |
| 2026-12-29 | P0/N1-A：登记 EMF+ 对象数据子类型 | 清单新增 24 项 BrushType、BitmapDataType、ImageDataType、MetafileDataType、RegionNodeDataType；扩展 AST 双向对账和按 domain 区分的标识，允许不同子类型域使用相同数值；所有新增状态保持“未审计” | 定向清单测试及 `go test ./... -count=1 -cover` PASS（99.9% Go 语句覆盖率）；`go test ./... -race -count=1`、`go vet ./...`、`git diff --check` PASS；子类型结构/语义/测试均为 0/24 | 待提交 | N1-A 仍未完成：枚举/标志位尚未纳入，整个清单仍不完整，不报告协议百分比 |
| 2026-12-29 | P0/N1-A：登记源码枚举与标志位 | 新增 195 项 EMF/EMF+ 枚举与标志位，按 domain 独立登记；常量校验支持 `iota`、别名、位运算及组合掩码；允许枚举别名和跨 domain 重复值，并新增表达式计算/清单完成态测试；所有新增条目仍为“未审计” | 定向清单与表达式测试 PASS；各 domain 结构/语义/测试均为 0；`go test ./... -count=1 -cover` PASS（99.9% Go 语句覆盖率）；race、vet、`git diff --check` PASS | 待提交 | 仅纳入当前源码中识别的常量域，尚未按 MS-EMF/MS-EMFPLUS 逐域核对规范完整性；`pendingKinds` 保留 `enumeration`、`flag`，不报告协议百分比 |

| 2026-12-29 | P3：Arc 族（EMR_ARC/CHORD/PIE/ARCTO/ANGLEARC/SETARCDIRECTION） | 按 MS-EMF 18.0 §2.3.5.1/§2.3.5.2/§2.3.5.3/§2.3.5.4/§2.3.5.15/§2.3.11.9 与 Windows GDI 实测补齐：AD_COUNTERCLOCKWISE/AD_CLOCKWISE 枚举与 DC 默认、Save/Restore；SETARCDIRECTION 严格/兼容非法值与截断诊断；ARC/CHORD/PIE 严格长度与仅描边/填充语义；ARCTO 归一点、非路径 current 连线、路径内追加不破坏 figure、current 更新为实际终点；ANGLEARC uint32 半径/float32 角度、正负扫掠、>360° 多圈、零扫掠、路径内连线及极值饱和防 panic；Raster pie/chord 闭合描边与空笔刷/极端输入防护；RenderBackend 弧填充/描边遵循 PolyFillMode evenOdd。新增 arc_playback_test.go、arc_raster_test.go、arc_render_test.go；台账登记两枚 ArcDirection 枚举（408 条）并修正六条弧记录真实章节/实现/测试链接 | `go test ./... -count=1` PASS；`go test ./... -count=1 -cover` PASS（Go 语句覆盖率 99.9%，非协议覆盖率）；`go test ./... -race -count=1` PASS；`go vet ./...` PASS；`git diff --check` PASS；`go test ./... -run '^TestProtocolCoverageLedger$' -v` PASS（MS-EMF 记录结构 6/119，其余源常量均为 0，弧族记录语义/测试保守保留未审计） | 待提交 | 仍未完成：GraphicsMode 弧 MUST（EMR_SETGRAPHICSMODE 尚无记录常量）、SETARCDIRECTION 对 ELLIPSE/RECTANGLE/ROUNDRECT 的采样/填充接入、ERASE 等方向相关记录、精确 GDI/亚像素差分及真实文件回归；不得宣称协议 100% |
| 2026-12-29 | P3：多几何族 14 条记录（POLYBEZIER/POLYGON/POLYLINE、POLYBEZIERTO/POLYLINETO、POLYPOLYLINE/POLYPOLYGON 及 16-bit 变体） | 新增 `poly.go` 结构验证并在扫描/解析/回放接入严格与兼容模式：校验固定头、声明计数、数组截断/越界、整数溢出及 `MaxPoints`，严格模式零绘制，兼容模式逐条诊断后继续；回放覆盖 32/16-bit 有符号点、Polygon 填充与闭合描边、开放折线与多组独立绘制、未引用尾点和空组 no-op；实现 16-bit 相对坐标和路径记录；32-bit `POLYBEZIERTO` 按规范裁剪不完整尾组且不推进当前位置；新增 `poly_structure_test.go`、`poly_playback_test.go`、`poly_render_test.go`、`poly_raster_test.go`，覆盖畸形流/兼容诊断/零副作用、合法回放、`RenderBackend` 路径请求、SVG、`RenderToImage` 和 `RasterDevice` 像素/填充模式/记录路径；台账更新 14 条真实章节、实现/测试链接及证据，仅将结构状态晋级“结构完成” | 定向 Poly 结构/回放/后端/光栅测试 PASS；`go test ./... -count=1` PASS；`go test ./... -count=1 -cover` PASS（Go 语句覆盖率 99.9%，非协议覆盖率）；`go test ./... -race -count=1` PASS；`go vet ./...` PASS；`git -c core.whitespace=cr-at-eol diff --check` PASS；`go test . -run '^TestProtocolCoverageLedger$' -v -count=1` PASS（MS-EMF 记录结构 20/119，语义 0/119，测试 0/119；其余源常量的结构/语义/测试均为 0） | 360efaa | 语义/测试仍保留“未审计”：多组记录采用 GDI 每组至少两点策略，与规范措辞的差异仍待审计；`POLYBEZIERTO` 尾部裁剪、Bezier 展平和扫描转换/像素舍入未做精确 GDI/抗锯齿或真实文件差分；其他记录/枚举域及 EMF+ 独立对象覆盖仍未完成，不得宣称协议 100% |
| 2026-12-29 | P0/N1-A/P3：ColorAdjustment 目录及 EMR_SETCOLORADJUSTMENT/EMR_EXTFLOODFILL 洪泛批次 | 对账并登记 ColorAdjustment（CA_NEGATIVE/CA_LOG_FILTER）、Illuminant（9 项）与 FloodFill（2 项）共 13 个源常量；台账共 421 条，其中 MS-EMF/MS-EMFPLUS 枚举与标志位 210 条（96/114）。`EMR_SETCOLORADJUSTMENT` 解码保存完整 12 字段，校验记录/对象尺寸与截断并生成严格/兼容诊断，保留有符号范围及原状态，支持 SaveDC/RestoreDC；`EMR_EXTFLOODFILL` 校验布局与 FloodFillMode，非 Raster 后端可观测 Unsupported，Raster 按当前画刷/图案/ROP2/clip 进行迭代四邻接填充，并以独立 BFS 对照测试随机网格、稀疏大画布、裁剪、透明等行为。更新双语 README、覆盖矩阵和证据边界；新三域及两条记录保守保持“未审计”，原有 20 条结构完成项语义/测试仍未审计。 | 定向 CA/洪泛/分发测试与 `go test . -count=1 -run '^(TestProtocolCoverageLedger|TestSetColorAdjustment.*|TestExtFloodFill.*|TestFloodFill.*|TestPlayRecordParams|TestPlayRecordDrawingDispatch)$'` PASS（新三域结构/语义/测试均为 0，MS-EMF 记录结构 20/119、语义与测试 0/119）；`go test ./... -count=1` PASS；`go test ./... -count=1 -cover` PASS（Go 语句覆盖率 99.9%，非协议覆盖率）；`go test ./... -race -count=1` PASS；`go vet ./...` PASS；`git -c core.whitespace=cr-at-eol diff --check` PASS | bab5254 | ColorAdjustment 仅为 DC 状态，未实现颜色数学、STRETCH_HALFTONE 位图集成或 EMR_DELETEOBJECT 专门生命周期；洪泛仅 Raster 近似，不保证精确 GDI 或抗锯齿，其他后端仅报告 Unsupported，额外尾随负载规则未完成审计。清单 `pendingKinds` 保留、`inventoryComplete=false`，不得宣称协议 100% |
| 2026-12-29 | P0/N1-A/P3：EMR_EXTCREATEPEN / LogPenEx 扩展笔批次 | 对账并登记 9 个源常量：PenStyle 枚举 `PS_COSMETIC`（0，与 `PS_SOLID` 的值 0 按 domain/name 区分别名）、`PS_ALTERNATE`（8），PenStyleFields 的 `PS_GEOMETRIC`（0x00010000），以及 LogPenEx 使用的 HatchStyle 6 项（`HS_SOLIDCLR`=6..`HS_DITHEREDBKCLR`=11，交叉引用待审计）；台账共 430 条，其中 MS-EMF/MS-EMFPLUS 枚举与标志位 219 条（105/114）。`EMR_EXTCREATEPEN` 校验 52 字节最小记录、`NumStyleEntries` 数组长度、可选 DIB 区间对齐/非重叠/越界及 `LogPenEx` 线型/画刷/hatch/ColorUsage 关系；严格/兼容模式生成诊断且失败不修改对象表。回放保存扩展笔状态（含自持有 entries 副本）及可选 DIB 解码纹理，按几何/cosmetic 单位计算笔宽；`PS_USERSTYLE` 条目缩放后驱动 SVG 描边宽度、端帽、连接、miter、dash 与 DPI，Raster 作实线/超采样近似并对 NaN/Inf、极端线宽/坐标及无笔/`PS_NULL` 路径加防护。更新双语 README、覆盖矩阵和台账；新增 `extcreatepen_test.go`（14 项）、`extcreatepen_render_test.go`（7 项），`FuzzRecordStream` 增加 6 条扩展笔种子。 | 扩展笔定向与相关回归 `go test . -run '^(TestPlayExtCreatePen\|TestExtCreatePen\|TestExtendedPen\|TestLegacyPenWidthFiniteGuard\|TestExtCreatePenRender)' -count=1 -v` PASS（23 个顶层测试）；`go test . -run '^$' -fuzz '^FuzzRecordStream$' -fuzztime=10s -parallel=1 -count=1` PASS（37,754 execs，203 total interesting，无崩溃/挂起）；`go test . -run '^TestProtocolCoverageLedger$' -v -count=1` PASS（MS-EMF 记录结构 20/119、语义/测试 0/119；新增枚举/标志域结构/语义/测试均 0）；`go test ./... -count=1` PASS；`go test ./... -count=1 -cover` PASS（Go 语句覆盖率 99.9%，非协议覆盖率）；`go test ./... -race -count=1` PASS；`go vet ./...` PASS；`git -c core.whitespace=cr-at-eol diff --check` PASS | 246ae23 | `EMR_EXTCREATEPEN` 与新增源常量项保守保留“未审计”；`pendingKinds` 保留、`inventoryComplete=false`，不报告协议百分比。可选 DIB 在区间合法时尽力解码保存，不支持/超限/非法图像不升级为记录错误但仅 `pattern=nil`、不参与描边，`BS_PATTERN` 不解码。Raster 不做真实虚线、端帽/连接/miter、纹理或 hatch；SVG 几何笔旋转/剪切下笔宽与 dash 的精确变换、内置线型与 `PS_ALTERNATE`/`PS_INSIDEFRAME` 的精确 GDI 行为、`BS_NULL`/`PS_NULL` 全路径、hatch/pattern 纹理绘制、`BS_DIBPATTERNPT` 指针语义、Windows GDI 差分、结构化 Inspect 访问及 §2.2.20 逐句审计仍待完成。 |
| 2026-12-30 | P3：Raster 路径多环填充修复与真实 wire 几何回归 | 修复 `RasterDevice.fillPath`（[raster.go](D:/github/go-emf/raster.go)）：原先逐个 figure 调用 `fillPolygon`，嵌套路径的内环被独立填实而无法挖洞。现将有效环映射到设备坐标后交给新的 `fillRingsScan` 一次扫描：复用 `fillSpanROP` 的画刷/图案/ROP/clip 路径，WINDING 对整个区域累计有向环绕数，ALTERNATE 对全部交点成对填充；公共单环 `fillPolygon`/`fillPolygonScan` 行为保留。`fillPath` 增加 `hasBrush()` 防护，`BS_NULL` 不填充但 `EMR_STROKEANDFILLPATH` 仍可仅描边；`fillPolygon` 与多组 `EMR_POLYPOLYGON` 的逐组语义不变。新增未跟踪测试 `clip_raster_wire_geometry_test.go`：strict `Parse`/`Play` 真实记录流，对照独立像素填充与轴对齐宽 2 描边 oracle；覆盖嵌套环（WINDING 同向实心/反向挖洞，ALTERNATE 两种方向均挖洞）、pattern + 负画刷原点 + `INTERSECTCLIPRECT` + XOR、空画刷、路径消费/ABORT、仅填充/仅描边/先填后描、未闭合尾以及路径外 `LINETO` 立即绘制；另含自交星形与多边形实色/pattern/空画刷回归。仅向 `docs/protocol-coverage.json` 的六条 Path 记录及 `EMR_POLYGON` 补充实现、测试链接和保守 notes，所有结构/语义/测试状态保持“未审计”，并同步双语 README 与覆盖矩阵。 | `go test . -run '^TestClipRasterDIRECTWire(PolygonFill\|PathFillAndStroke)$' -count=1 -v` PASS（多边形 6 项、路径 14 项子测试）；`go test ./... -count=1 -timeout 180s` PASS（`ok github.com/jilieryuyi/go-emf 13.087s`）；`go vet ./...` PASS；`git diff --check`、`gofmt -l raster.go clip_raster_wire_geometry_test.go` 无输出；修改台账后复跑 `TestProtocolCoverageLedger` PASS | 待提交 | 仅为纯 Go Raster 与独立自写 oracle 对整数直线路径/轴对齐描边的近似验证，不是 Windows GDI 差分，也未跑本轮 race/coverage/有界 fuzz。未验证曲线展平与洞组合、世界/视口变换/缩放/旋转、点容量/溢出、重复顶点精度边界、复杂 join/虚线/纹理描边或其他后端新回归；未做完整结构/语义/Path 协议审计，不宣称协议 100% |

| 2026-12-30 | P3：裁剪区域与保存恢复有界 fuzz 种子 | 生产代码本轮未改；在既有 `fuzz_test.go` 的 `FuzzIsEMFAndValidate` 追加 2 条完整合法真实 wire 流（五模式非规范可合并 `RegionData`、空/零数据 Copy、矩形裁剪、偏移、元区域、`SELECTCLIPPATH` 的 UnsupportedWarn、SAVE/OFFSET/EXCLUDE/RESTORE），在 `FuzzRecordStream` 追加 9 条单记录体种子（有限/零数据 Copy、AND、DIFF、OFFSET、SETMETARGN、SAVEDC、RESTOREDC(-1)、SELECTCLIPPATH Copy），无新 target。定向记录流与裁剪 oracle 回归覆盖有限区域规范化/五模式、严格与兼容失败原子性、非别名快照；为 8 条裁剪及保存恢复记录补齐实现/测试链接与保守 notes，状态保持“未审计”，同步覆盖矩阵与双语 README。 | `go test . -run '^$' -fuzz '^FuzzIsEMFAndValidate$' -fuzztime=25s -parallel=1 -timeout=180s -count=1` PASS（baseline 249/249，实际 execs 307269，new interesting 5/total 254）；`go test . -run '^$' -fuzz '^FuzzRecordStream$' -fuzztime=25s -parallel=1 -timeout=180s -count=1` PASS（baseline 212/212，实际 execs 80982，new interesting 98/total 310）；两者无 crash/hang。普通种子回归 PASS；修改文档与台账后 `go test . -run '^(TestProtocolCoverageLedger\|TestClipRecords.*\|TestCanonical.*\|TestParseRegionData.*\|TestRegionBudgetsAtomicAndExtremeCoordinates\|TestClipRasterDIRECTWire(PolygonFill\|PathFillAndStroke\|PATBLT))$' -count=1 -timeout 180s` PASS（5.116s），`go test ./... -count=1 -timeout 180s` PASS（4.520s），`go vet ./...` PASS；`gofmt -l fuzz_test.go` 无输出，`git -c core.whitespace=cr-at-eol diff --check` PASS | 待提交 | 无生产 bug 被本轮 fuzz 发现，无新生产修复。仅为本地 Windows 单 worker、Go 缓存开启的 2 个 target 各 25 秒健壮性证据；未运行其余两个 target、长期/全矩阵 fuzz、独立 GDI 差分或真实文件差分，也未跑本轮 race/coverage。`EXTSELECTCLIPRGN` 非规范输入采用本地非重叠紧包围政策；任意非矩形路径裁剪仍为 Unsupported，`EXCLUDE`/`OR`/`XOR`/`DIFF` 从无界默认区域不支持；保存恢复仅验证已覆盖 DC 状态，Raster 裁剪为近似实现。未完成完整结构/语义/测试审计，不宣称协议 100% |

| 2026-12-30 | P3：区域绘制四记录与真实 wire 裁剪回放回归 | 完成 `EMR_FILLRGN`/`EMR_FRAMERGN`/`EMR_INVERTRGN`/`EMR_PAINTRGN` 的 wire 解码、Bounds 政策及纯 Go Raster 区域绘制：按正向整数仿射映射绘制原样源几何，显式/当前实色或 24 位 DIB 图案画刷、对角边框蚀刻、ROP2、反转，经有效 clip/元区域逐像素门控。新增未跟踪 `region_ops_wire_test.go` 两项顶层测试：真实 wire 的有限裁剪组合/排除/偏移、像素缩放/世界窗口视口映射、图案原点、多层 SAVE/RESTORE、坏 Bounds 严格/兼容恢复及重放，对比独立像素 oracle。台账四条补真实规范章节/链接与实现/测试证据，保守保持三状态“未审计”；同步双语 README 与覆盖矩阵。 | 区域定向双测试 PASS（3.250s）；台账定向 PASS；`go vet ./...` PASS；`go vet ./...` PASS；完整单测 `go test ./... -count=1 -timeout 180s` PASS（`ok github.com/jilieryuyi/go-emf 1.400s`）；工作区台账为合法 UTF-8 无 BOM、无 CR，`git -c core.whitespace=cr-at-eol diff --check` PASS。本批改动种子后已有两 target 各 10s、parallel=1 的有界 fuzz 均 PASS（`FuzzIsEMFAndValidate` 41,823 execs、`FuzzRecordStream` 14,716 execs；无 crash/hang）。 | 待提交 | 仅为本地纯 Go Raster 近似和独立自写 oracle，不是 Windows GDI 差分；COPY 不透明、hatch/复杂纹理及 alpha 未精确验证，非 Raster、负/非整数/曲线/非对角映射不支持，图案/映射仅覆盖已验证正轴整数组合，未跑本轮 race/长期 fuzz/真实文件差分。未完整协议审计，不宣称协议 100% |

| 2026-12-30 | P2/N1 局部：23 条固定宽度 DC 状态/变换记录 | 新增 `records_play_state.go`，对 23 条记录统一固定宽度 framing（12/16/24/32/36 字节）、派发、声明 Size 对齐/最小值/截断校验及按值提交；硬枚举与颜色保留字节非法不提交，软字段保真，SCALE 溢出原子拒绝、固定模式本地 no-op，世界变换保留 float32 位型与 LEFT/RIGHT GDI 顺序，全字段 SAVE/RESTORE 保真。新增 `state_records_test.go`、`state_records_transforms_test.go`、`state_records_snapshot_test.go`、`state_render_test.go`，共 21 个顶层测试覆盖真实 wire 正反例、变换、嵌套/位级/对象隔离快照和有限真实 SVG/Raster 独立 oracle。台账为 23 条补实现/测试链接与保守 notes，MS-EMF record 结构完成 42/119，语义 0/119、测试 0/119；同步双语 README、覆盖矩阵与本日志。仅结构标注，保留原有弧方向缺口和受限消费者说明。 | `go test . -run '^TestStateRecords' -count=1 -v` PASS（21 个顶层测试）；`go test ./... -count=1` PASS（0.823s）；`go vet ./...` PASS；`go test ./... -race -count=1` PASS（7.518s）；`gofmt -l records_play_state.go state_render_test.go state_records_test.go state_records_transforms_test.go state_records_snapshot_test.go` 无输出；`git -c core.whitespace=cr-at-eol diff --check` 无输出；修改台账后 `go test . -run '^TestProtocolCoverageLedger$' -v -count=1` PASS（MS-EMF/record/: structure 42/119, semantics 0/119, tests 0/119）。 | 待提交 | 仅有限独立自写 SVG/Raster oracle 回归，不是 Windows GDI 差分；`bkMode`、`stretchMode`、`mapperFlags`、`icmMode`、`layout`、`textBreakExtra`、`textJustification` 仅保存状态。SCALE 舍入/溢出为本地政策，miter 非所有位型可渲染，新 Raster 像素仅 COPY/XORPEN 与有限映射，新 SVG 文本/布局未专项验证，未完成完整结构/语义/测试审计。未运行本批 coverage、fuzz、跨平台 build 或真实文件/GDI 差分，不宣称 P2/N1 或协议 100% 完成。 |
| 2026-12-30 | P2/N1 局部：有限调色板记录与独立对象图恢复证据 | 生产实现覆盖 `EMR_CREATEPALETTE` / `EMR_SETPALETTEENTRIES` / `EMR_RESIZEPALETTE` / `EMR_SELECTPALETTE` 的有限本地校验与内部对象/选择状态：非零 `LogPalette` 条目、Reserved 后 wire B/G/R（RGBA 不透明）、声明边界/对齐及本地范围/容量校验，`DEFAULT_PALETTE` 为全新的 256 项 3/3/2 替代；深克隆独立调色板及对象表，删除选中对象恢复本地默认。`palette_records_test.go` 新增真实严格 wire SAVE/编辑/增长/删除/嵌套 RESTORE 及默认选择隔离回归；修正 `state_records_snapshot_test.go` 嵌套失败测试为深拷贝值 oracle 并显式检查失败前后原始 live 选中指针、对象表映射与栈结构不变。台账同步规范章节、实现/测试链接和有限 notes，调色板、对象生命周期关联及颜色空间占位共 14 项三状态均保守保持“未审计”。不实现设备调色板/索引映射/渲染颜色、WCS/ICC 或完整 GDI；`REALIZEPALETTE` 仍仅长度门槛，`COLORCORRECTPALETTE` 仅占位 no-op。定向回归通过；最终全量与 vet 结果另核实，不外推为规范审计完成。 |
| 2026-12-30 | P2/N1 局部：对象表四条记录真实 wire 与有限矩形消费证据（继承生产实现） | `records_play_objects.go` 接入 `EMR_CREATEBRUSHINDIRECT`、`EMR_CREATEPEN`、`EMR_SELECTOBJECT`、`EMR_DELETEOBJECT`，按四条 24/28/12 字节本地固定长度政策进行严格/兼容 framing、字段、stock/缺失句柄与资源校验；严格拒绝不提交对象或选择，兼容定位诊断后跳过且保留旧状态。`object_table_records_test.go` 覆盖直接回放矩阵；`object_table_wire_test.go` 继承三个真实 wire 顶层测试（严格原子拒绝与兼容恢复、Unsupported 策略、容量与字段校验顺序）。本段追加 `TestObjectTableRenderEvidence`：合法完整 wire 经严格 `Play` 与 `RenderBackend`/`renderProbe` 验证矩形有限消费，覆盖创建未选、显式选择、同句柄替换后未重选仍消费旧身份、重选切换、删除选中回默认及 `BS_NULL`/`PS_NULL` 独立抑制；只验证有限回调，不宣称 hatch 图案化、精确 GDI、SVG/Raster 像素、复杂变换、非矩形消费者或完整对象生命周期。台账本批仅将四条更新为结构完成并给出真实章节/有限 notes，MS-EMF 记录结构 61/119、语义 0/119、测试 0/119，继承 15 条结构状态和 430 条清单及 `inventoryComplete=false` 保留；同步双语 README、§4.11、§5.4 与本证据边界。继承几何 15 条定向结果沿用前批日志，本段未独立重跑其定向选择器，已运行最终全量。 | 本批 `go test . -run '^TestObjectTableRenderEvidence$' -v -count=1` PASS（2.357s）；最终 `go test ./... -count=1 -timeout=180s` PASS（0.681s）；`go test ./... -race -count=1 -timeout=180s` PASS（5.657s）；`go vet ./...` PASS；`gofmt -l` 检查涉及的 13 个 Go 文件无输出；`go test . -run '^TestProtocolCoverageLedger$' -v -count=1` PASS（0.20s，MS-EMF/record/: structure 61/119, semantics 0/119, tests 0/119，其它域结构/语义/测试仍为 0）；`git -c core.whitespace=cr-at-eol diff --check` 无空白错误。 | 待提交 | 仅对象表四条且有限本地政策，语义/记录级测试审计仍未完成；完整 GDI 生命周期/错误分类、精确样式/图案/变换/像素等价及广域消费者未审计，不报协议总百分比。未运行 coverage、fuzz、跨平台 build 或真实文件/GDI 差分。 |
| 2026-12-30 | P2/N1 局部：调色板效果的固定 wire framing 与 Unsupported 策略 | `records_play.go` 新增 `playPaletteEffectRecord`，`EMR_REALIZEPALETTE` 校验严格本地固定 8 字节、`EMR_COLORCORRECTPALETTE` 校验 24 字节；声明 Size 必须 4 字节对齐、至少固定字段且不超出实有数据，额外声明扩展拒绝。畸形记录严格定位 `ErrInvalidEMF`/`ErrTruncated` 且原子不执行，兼容由 handler 定位诊断并跳过且保留调色板/对象/快照；`nReserved` 为未定义且未使用字段，不限制位型，对象索引/条目范围/冲突规则未验证。有效 framing 后设备调色板映射与 WCS 校正未实现，按 `UnsupportedPolicy` Fail/Warn/Ignored 明示，不改调色板、DC 或栈，不视为规范 no-op。`names.go` 将 COLORCORRECT 的最小声明长度修为 24。新增 `palette_wire_test.go` 五个顶层测试覆盖 12 组合策略、默认 Warn 与同一 EMF 重放（诊断累计、DC 重置）、直接 framing 矩阵、reserved 任意位型及完整 wire 畸形 scanner/handler 分工；调整旧 NoOps/Params。台账仅将两条从历史占位改为“结构完成”，语义/测试仍“未审计”；MS-EMF 记录结构 63/119、语义 0/119、测试 0/119，全部 430 条清单和 `inventoryComplete=false` 保留；同步双语 README、§4.11、§5.1、§5.4。 | 本批 `go test . -run '^TestPaletteEffect' -count=1 -timeout=120s` PASS（2.772s，五个新顶层测试）；`go test . -run '^TestProtocolCoverageLedger$' -v -count=1` PASS（内部 0.21s；MS-EMF/record structure 63/119, semantics 0/119, tests 0/119）；最终 `go test ./... -count=1 -timeout=180s` PASS（0.812s）；`go test -race ./... -count=1 -timeout=180s` PASS（5.570s）；`go vet ./...` PASS；`gofmt -l names.go records_play.go records_play_test.go palette_wire_test.go` 无输出；更新文档后 `git -c core.whitespace=cr-at-eol diff --check` 无输出。 | 待提交 | 仅有限结构和策略证据，非 Windows GDI 对照；不实现设备/索引色映射、WCS/ICC 或色彩管理消费者，不验证 `ihPalette` 索引/范围/冲突；兼容 raw scanner 对 raw Size<8 可静默停在 prefix，其他畸形 framing 由 handler 诊断后继续，均非接受畸形记录。继承对象表批次生产实现与本轮修改共存，未提交。 |
| 2026-12-30 | P2/N1 局部：11 条 escape/OpenGL/像素格式/UFI/ICM/颜色匹配记录的 framing、字段 MUST 与 Unsupported 策略 | `records_play.go` 的 11 个静默占位 case 合为 `playEscapeEffectRecord`（实现在 `records_play_escape.go`），`names.go` 上调 6 个固定字段最小值（GLSBOUNDEDRECORD 28、PIXELFORMAT 48、SETICMPROFILEA/W 20、SETLINKEDUFIS 20、COLORMATCHTOTARGETW 24）。声明 Size 须 4 字节对齐、不小于固定字段、不超出实有数据且覆盖计数负载；计数以 uint64 求和（LINKEDUFIS 的 count×8 防 32 位乘法回绕）。字段 MUST：PIXELFORMAT nVersion=0x0001 且不得同时含 PFD_DOUBLEBUFFER/PFD_SUPPORT_GDI；DRAW/EXT/NAMED iEscape 须为 MetafileEscapes 值；NAMED cjDriver 偶数且≥2、仅校验 DriverName 末两字节为零（合法线帧至少 24 字节）；COLORMATCHTOTARGETW dwAction 1..3、dwFlags 0/1。Bounds、UFI 与 Reserved、ICM dwFlags 不解释；ICM/颜色匹配名字与数据 opaque，不校验终止符或偶数长度。畸形严格定位 `ParseError`（ErrInvalidEMF/ErrTruncated）且不提交，兼容 handler 定位诊断后跳过（raw scanner 既有限制保留：兼容对 raw Size<8 可静默停在 prefix）。合法 framing 不实现打印机 escape/OpenGL/像素格式协商/字体链接/ICM/WCS/ICC，而按 UnsupportedPolicy Fail/Warn/Ignored 明示，非规范 no-op，不改 DC/对象表/调色板/快照/栈；`Diagnostics()` 跨重放累计而 DC 重新初始化。新增 `escape_effects_test.go` 四个顶层测试与 `escape_effects_wire_test.go` 三个顶层测试，调整旧 `TestPlayRecordParams`/`TestPlayRecordNoOps`。台账仅 11 条改为“结构完成”，语义/测试仍“未审计”；MS-EMF 记录结构 74/119、语义 0/119、测试 0/119，全部 430 条及 `inventoryComplete=false` 保留；同步双语 README、§4.11、§5.1、§5.4。 | 本批定向 `go test . -run '^TestEscapeEffectRecords' -v -count=1 -timeout=120s` PASS（0.186s，七个新顶层测试全部 PASS）；存量回归 `go test . -run '^TestPlayRecordParams$|^TestPlayRecordNoOps$' -count=1 -timeout=120s` PASS（0.099s）；台账 `go test . -run '^TestProtocolCoverageLedger$' -v -count=1 -timeout=120s` PASS（0.358s；MS-EMF/record structure 74/119, semantics 0/119, tests 0/119）；最终全量 `go test ./... -count=1 -timeout=240s` PASS（0.816s）；最终 `go test -race ./... -count=1 -timeout=240s` PASS（7.345s）；`go vet ./...` PASS；`gofmt -l records_play_escape.go records_play.go names.go records_play_test.go escape_effects_test.go escape_effects_wire_test.go` 无输出；`git -c core.whitespace=cr-at-eol diff --check` 无输出。 | 待提交 | 仅自写非 Windows GDI 对照的结构/策略证据；不实现真实打印机驱动、OpenGL、像素格式协商、字体链接或 ICM/WCS/ICC 色彩语义，不宣称 100%；语义/测试仍未审计。兼容 raw scanner 对 raw Size<8 可静默停在 prefix，其余畸形由 handler 诊断后继续，均非接受畸形记录。 |
| 2026-12-30 | P1/N1 局部：EMR_COMMENT 全族 framing、公共注释结构与 Unsupported 策略，并晋级 EMR_COMMENT/EMR_HEADER/EMR_EOF 结构证据 | 新增 `records_play_comment.go`（9 个函数），`emf.go` 新增 `commentGroupDepth`/`commentGroupFirst`、`type commentGroupMark` 与 `recordVariableDataError` 钩子，使无状态扫描（严格 Parse/Validate/Records/Iterate）与 Play 的 `playComment` 共用判定；Play 末尾检查未闭合 BEGINGROUP 并重置，`records_play.go` 删除旧静默 `playComment`。EMR_COMMENT 固定 12 字节 Type/Size/DataSize，声明 Size 须 4 字节对齐、≥12、不超实有且 DataSize≤Size-12；DataSize 仅计 CommentIdentifier+CommentRecordParm，不含自身与 AlignmentPadding，返回精确 DataSize 字节且不复制，padding 与未归属尾字节忽略。标识派发：负载不足 4 字节或未知首字私有数据为合法无副作用 no-op（全部策略静默接受）；首字 `0x2B464D45` 交既有 `playEMFPlus` 流式回放/上限/Header/GetDC GDI 挂起恢复，EMF+ 内部畸形仅在 Play 定位（外层注释偏移/索引+EMF+ 类型）。EMFSPOOL 须 ≥8 字节、标识 `0x544F4E46`（"TONE"）且至少一条内嵌记录（恰 8 字节拒绝），内嵌字体定义记录不解析；PUBLIC 须 ≥8 字节：BEGINGROUP 固定 28 字节（RectL+nDescription，仅检查 UTF-16 描述 n×2 界限），ENDGROUP 无参数；组深度仅 Play 维护，未匹配 ENDGROUP 立即定位拒绝（严格 malformed、兼容一条定位诊断），未闭合 BEGINGROUP 在完整 Play 到 EOF 后报告最外层；保留 0x40 UNICODE_STRING/0x80 UNICODE_END 按 MUST NOT be used 拒绝；MULTIFORMATS 固定 28 字节+CountFormats×16 EmrFormat（uint64 防溢出），offData 相对 PUBLIC payload 起点须 4 字节对齐，EPS 的 EmrFormat.Version 须为 1 且先于零长检查，EPS sizeData==0 或不足 32 字节 EpsData 为 ErrTruncated，非 EPS 零长仅查对齐、不占区间且 Version 不解释，数据区间不得覆盖格式头、超 Size 或彼此重叠，仅 EPS 进一步校验 EpsData.SizeData∈[32,sizeData] 与 EpsData.Version==1，Points/PostScriptData、ENHMETA("FME ") 与未知签名数据 opaque；WINDOWS_METAFILE 固定 24 字节，Reserved(u16)/Flags(u32) 按规范写入方 MUST 为零强制（读者不解释，属本地取舍），WinMetafileSize 不越界，Version/Checksum/嵌入 WMF opaque。良构 EMFSPOOL/MULTIFORMATS/WMF/未知公共类型按 UnsupportedPolicy Fail/Warn/Ignored 明示，非规范 no-op，不改 DC/对象表/调色板/快照/栈；畸形在严格 Parse/Validate/Records/Iterate 定位 `ParseError` 拒绝且不返回部分结果（与策略无关），兼容 handler 一条定位诊断后整条跳过并继续后续记录（raw scanner 先拒绝 Size<8/非对齐/超 MaxRecordBytes，兼容对 raw 级错误可静默停在 prefix）。新增 `records_comment_test.go` 6 个顶层 direct 测试与 `records_comment_wire_test.go` 5 个顶层 wire 测试，`records_play_test.go` 的 `TestPlayCommentVariants` ①②改为严格 framing 拒绝断言。台账 `docs/protocol-coverage.json` 仅三条：EMR_COMMENT 为本批新实现晋级；EMR_HEADER、EMR_EOF 为既有 P1 严格结构校验的证据补登记（本批不改其生产代码，Bounds/Frame/Device/Millimeters/Micrometers 一致性、palette 条目复制/消费等缺口保留）；三条均更新章节/URL/文件与测试链接/notes，结构完成、语义/测试未审计。同步路线图 §4.11/§5/§5.1 与本日志、双语 README。 | 定向 `go test . -run '^TestComment' -count=1 -v -timeout=180s` PASS（0.095s，6 个 direct + 5 个 wire 顶层测试全部 PASS）；存量 `TestPlayEMFPlusSplitAcrossComments`/`TestPlayPlusCommentAndModeRecords`/`TestPlayCommentVariants` PASS（0.096s）；台账 `go test . -run '^TestProtocolCoverageLedger$' -v -count=1` PASS（MS-EMF/record/: structure 77/119, semantics 0/119, tests 0/119）；全量 `go test ./... -count=1 -coverprofile=… -timeout=300s` PASS（1.178s，coverage 99.0%，`records_play_comment.go` 9 个函数均为 100.0%）；`go test -race ./... -count=1 -timeout=300s` PASS（6.554s）；`go vet ./...` PASS；`gofmt -l records_play_comment.go emf.go records_play.go records_play_test.go records_comment_test.go records_comment_wire_test.go` 无输出；`git -c core.whitespace=cr-at-eol diff --check` 无输出。 | 待提交 | 仅自写规范对照的结构/策略证据，不宣称 100%；不实现嵌入 EMFSPOOL 字体、多格式图像或嵌入 WMF 的回放/渲染，EMF+ 仅沿用既有委派且语义未审计；WMF Reserved/Flags 按写入方 MUST 为零强制属本地取舍，非 EPS 零长数据不占区间且 Version 不解释；兼容 raw scanner 旧限制保留，非严格模式不执行 validateHeader 与 EOF/尾随/nBytes/nRecords 检查；EMR_HEADER/EMR_EOF 仅证据晋级，全部记录语义/测试仍未审计。 |
| 2026-12-30 | P3：路径录制、`SELECTCLIPPATH` 设备空间路径裁剪与 `WIDENPATH` 非零环绕（批量渲染差异 s12~s13） | 依据 [docs/batch_test.md](D:/github/go-emf/docs/batch_test.md) 对 D:\emf\emf 855 个 EMF 的逐像素对比与 s2~s11 修复，本轮处理路径族残余：`records_play_geom.go` 的 `RECTANGLE`/`ELLIPSE`/`ROUNDRECT` 与 `ARC`/`CHORD`/`PIE` 在 `inPath` 时经 `appendFigure` 写入 pending path 而不立即绘制（`SETPIXELV` 例外仍立即绘制），`BEGINPATH` 重置路径，`ABORTPATH` 丢弃并清 `widened`，`FILLPATH`/`STROKEPATH`/`STROKEANDFILLPATH` 消费后复位并退出 `inPath`；`records_play.go` 的 `selectClipPath` 取代原 `clipUnsupported`，取 `polygons()` 经 `toDevice` 固化为设备空间 `clipPathRegion`（`evenOdd = polyFillMode!=WINDING && !widened`），以 `gdiClipPath` 节点经 `combineClipNode` 与既有矩形/表达式按 AND/OR/XOR/DIFF/COPY 组合（无界下 OR/XOR/DIFF 仍走 `clipUnsupported`，空路径 no-op，不消费路径），`playClipRecord` 的 `INTERSECTCLIPRECT`/`EXCLUDECLIPRECT`/`OFFSETCLIPRGN`/`EXTSELECTCLIPRGN`/`SETMETARGN` 增表达式分支；新增 `clip_expr.go`（389 行：`gdiClipOp`、`clipNode`、`clipPathRegion`、`effectiveClipNode`、`pathClipRegion`、`clipMask` 及像素中心单采样 `rasterizeClipPath`/`clipMaskFor`、`exprAllows`/`exprBounds`/`offsetClipNode`）；`path.go` 增 `widened`/`clearWidened`/`curveTo`/`appendFigure`/`polygons`（三次贝塞尔 `flattenCubic` 8 段）与 `lineSegments`，`playWidenPath` 置 `widened=true` 并逐段生成四边形；`dc.go`/`raster.go`/`records_play.go` 增 `clipExpr` 字段及 `clone`/`SAVEDC`/`RESTOREDC` 保存恢复，Raster 全部绘制入口（`inClip`/`clipBounds`/`inClipBounds`、`fillSpanROP`/`fillRectF`/`fillRingsScanMode` 等）接入，`fillPath` 对 widened 用非零环绕；`device_render.go` 的 `fillPath` 对 widened 强制非零环绕但不消费裁剪。新增 `clip_path_mask_test.go`（4）、`clip_path_widen_test.go`（6）、`clip_path_expr_test.go`（9）、`clip_path_stream_test.go`（5）、`clip_path_renderer_test.go`（3）共 27 个顶层测试，并更新 `clip_records_test.go`/`records_play2_test.go`/`poly_playback_test.go` 中原 `SELECTCLIPPATH` 报未实现/按 UnsupportedPolicy 拒绝的断言。台账 `docs/protocol-coverage.json` 仅同步 `MS-EMF:record:65`（`EMR_FLATTENPATH`）、`66`（`EMR_WIDENPATH`）、`67`（`EMR_SELECTCLIPPATH`）的 `implementationFiles`/`testFiles`/`testNames`/`notes`，67 的 `structureStatus` 由未审计改为结构完成（语义/测试仍未审计），65/66 三状态不变。批量渲染（`emfbatch.exe -scale 1` 对 855 文件，`compare2.py` 对比）：s11→s12→s12b→s13 状态由 major-diff 767/render-blank 58/minor-diff 28/identical 1/both-blank 1 变为 s13 的 major-diff 766、render-blank 58、minor-diff 28、identical 1、both-blank 1、near 1（新增 near 档）；`sample-clip-gdi` 由 major-diff（meanAbs 22.8709、gt48 10000、IoU 0.8476、诊断 1）升为 near（meanAbs 0.3214、maxAbs 53、gt16 606、gt48 2、IoU 0.9901、诊断 0）；`emfrec-path-flatten` meanAbs 33.9525→21.2836、IoU 0.7943→0.8984、gt48 13284→9565；`emfrec-path-widen` meanAbs 42.5986→32.359、IoU 0.8398→0.9172、gt48 17230→14060；`emfrec-path-abort` 诊断 1→0（像素不变）；`emfrec-path-widen-outline`、`raster-paths` 在 s12 首版回退后于 s12b 回到 s11 记录值（如 `emfrec-path-widen-outline` meanAbs 20.2253、IoU 0.946）；诊断总数 1266 条/177 文件/8 类 → 1262 条/173 文件/7 类（4 条 `SELECTCLIPPATH` 全部消除）。s13 全量 CSV/JSON/PNG 保留在 `D:\emf\_batch_harness`、`D:\emf\_batch_out`（仓库外取证产物，未纳入仓库）。同步更新路线图 P3 任务注记与 §5.2 中 `SETMETARGN`、`RECTANGLE`/`ELLIPSE`/`ROUNDRECT`、`CHORD`/`PIE`、`FLATTENPATH`/`WIDENPATH`/`SELECTCLIPPATH`/`ABORTPATH`/`EXTSELECTCLIPRGN` 行描述。 | `go vet ./...` PASS（退出码 0）；`gofmt -l clip_expr.go clip_path_expr_test.go clip_path_mask_test.go clip_path_stream_test.go clip_path_widen_test.go clip_path_renderer_test.go records_play.go path.go raster.go dc.go records_play_geom.go` 无输出；`go test -count=1 ./...` PASS（`ok github.com/jilieryuyi/go-emf 15.962s`，顶层测试 536 个 = 原 509 + 新 27）；`go test -count=1 -run 'TestProtocolCoverage' -v .` PASS（`TestProtocolCoverageLedger` 8.92s、`TestProtocolCoverageManifestCompletionState`、`TestProtocolCoverageValidationRejectsBadEvidence`，`ok ... 9.480s`）；批量全量 855 文件 `compare2_s13.csv` 实测与 [docs/batch_test.md](D:/github/go-emf/docs/batch_test.md) §10 记录一致。 | 待提交 | 仅为本地纯 Go Raster 与自写 oracle 回归及第三方参考 PNG 对比，不是 Windows GDI 差分，不宣称协议 100%；矢量/RenderBackend 不消费 EMF 裁剪（新测试固化忽略行为）；路径裁剪掩码仅像素中心单采样无抗锯齿，旋转/剪切下 rect 节点为轴对齐包围盒近似，路径快照不随变换移动而 rect 节点随变换重算；`WIDENPATH` 向零截断、逐段四边形、无端帽/连接/斜接/虚线、NULL 笔仍按宽度 1、忽略旋转/剪切法向；`SETPIXELV` 在 `inPath` 时仍立即绘制、`SETMETARGN` 在表达式下 no-op、`EXTSELECTCLIPRGN` 空 RgnCopy 清裁剪表达式但保留旧元区域；开放 `ARC`/`POLYLINE` 入路径按闭合区域；`emfrec-path-flatten`/`emfrec-path-widen` 的 IoU 仍略低于 s8 且仍 major-diff，s9 回落的 `emfrec-floodfill`、`pattern-fill-*-mono` 未恢复；EMF+ 渐变/对象/Effect、负视口镜像、调色板 `REALIZEPALETTE`、`emfrec-fillrgn-scaled` 非轴对齐/负缩放区域等 §11.1 项未处理；s1~s11 逐轮原始产物不在磁盘，仅 s12/s12b/s13 保留可复核；仅 `EMR_SELECTCLIPPATH` 晋级结构完成，路径族语义/测试均未审计。 |
| 2026-12-30 | P3 复核：s9 指标回落定性（洪泛与单色图案为假回归）并补回放级回归测试 | 依据 [docs/batch_test.md](D:/github/go-emf/docs/batch_test.md) §11.2 复核 s8→s9 指标回落：重读 s8 源码快照、用归档 s8 二进制重渲染并转储 `emfrec-floodfill.emf` 与 `pattern-fill-rect-mono.emf`，确认 `emfrec-floodfill`、`pattern-fill-rect-mono`、`pattern-fill-roundrect-mono` 为 s8 错误/退化输出（未解析调色板与 mono 图案，整画布涂满或整片涂黑）在 compare2 口径下得分更高的假回归，s9 起实现正确；3x 中心抽样口径下 s13 明显优于 s8（floodfill meanAbs 9.64 / gt48 1506；pattern-fill meanAbs 10.51/10.17、gt48 1371/1330，s8 为 40.53/43.59、3626/3841），残余差异归因于参考 mono 图案按 raw 分辨率绘制、参考 1 raw px 细线 + AA 与库 1px 描边画成 2 逻辑 px 的既有近似。新增 `floodfill_brush_test.go` 3 个完整 Parse/Play 回放测试（`TestExtFloodFillPlaybackResolvesBrushAndAreaPaletteIndex`、`TestExtFloodFillPlaybackHatchBrushUsesBackgroundColorAndOrigin`、`TestExtFloodFillPlaybackMonoBrushUsesBackgroundAndTextColors`）锁定 s9 起的调色板索引取色、hatch 前景/背景色与 brush origin、mono set→bkColor / clear→textColor 或 BK_TRANSPARENT 跳过；同步 `docs/protocol-coverage.json` 的 `EMR_CREATEBRUSHINDIRECT`、`EMR_EXTFLOODFILL`、`EMR_CREATEMONOBRUSH` 三条测试登记与 notes。本轮无生产代码改动，不回滚 s9，`hatch.go`/`dc.go`/`raster.go` 未改。 | `gofmt -l floodfill_brush_test.go` 无输出；`go vet ./...` 无输出；`go test -count=1 -run 'TestProtocolCoverage' .` PASS；`go test -count=1 ./...` PASS（顶层测试 536→539） | 待提交 | `emfrec-path-flatten`/`emfrec-path-widen` 的 s8→s13 IoU 差距仍待单独核对（是否同为 s8 未解析 mono/hatch 碰巧得分高）；可选独立改进项“1px 笔描边厚度/位置（2 逻辑 px 且外扩约 1px）”未处理；未重跑 855 全量（库二进制未变，s13 输出仍为当前口径）；台账三条记录三状态保持未审计。 |
| 2027-01-02 | 验证：以当前 HEAD `c77c979` 重建批量渲染器并全量重跑 855 个 EMF（s14） | 依据 [docs/batch_test.md](D:/github/go-emf/docs/batch_test.md) §10.7 的 s14 全量重跑验证：用当前仓库重新 `go build` 仓库外 harness（旧 s13 二进制另存 `emfbatch_s13.exe`），`emfbatch.exe -scale 1 -write -out D:\emf\_batch_out\s14 -json D:\emf\_batch_out\results_s14.json -timeout 12` 全量 855 个文件 1m9.69s 完成，0 解析/回放错误与 panic，诊断 1262 条 / 173 文件；`compare2.py` 生成 `compare2_s14.csv` 分类计数与 s13 完全一致（major-diff 766 / render-blank 58 / minor-diff 28 / both-blank 1 / identical 1 / near 1）；与 s13 逐项核对：CSV 除 `renderMs` 外所有列逐行一致，855 张 PNG MD5 全部相同，`results_s14.json` 除 `renderMs` 外无字段差异；3 个新增回放测试复跑全部 PASS。本轮无任何代码改动，复核结论在全量口径下复现。 | `emfbatch.exe` 全量 855/855 退出码 0；`compare2_s14.csv` 855 行与 `compare2_s13.csv` 除 `renderMs` 外零差异；`s14` 与 `s13` PNG MD5 0 个不同；`go test -count=1 -run 'TestExtFloodFillPlayback' -v .`（3 个回放测试含子用例）PASS（ok 0.560s）；`go test -count=1 ./...` PASS（ok 9.172s） | 待提交 | `emfrec-path-flatten`/`emfrec-path-widen` 的 s8→s13 IoU 差距仍待单独核对；可选独立改进项“1px 笔描边厚度/位置”未处理；s14 产物为仓库外归档（`D:\emf\_batch_out\s14\`、`results_s14.json`、`run_s14.log`、`compare2_s14.csv`），未覆盖 s12/s12b/s13；台账三状态保持未审计。 |

后续批次必须更新本表，并同步更新第 5、6 节覆盖矩阵。不得仅因代码中出现 case 就把记录状态标为完成。

## 12. 参考规范

- [MS-EMF: Enhanced Metafile Format](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emf/)
- [MS-EMFPLUS: Enhanced Metafile Plus Specification](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-emfplus/)
- [Windows GDI documentation](https://learn.microsoft.com/en-us/windows/win32/gdi/windows-gdi)

规范在线页面可能持续修订；实施时需锁定具体版本/修订日期，并在覆盖矩阵中记录章节和勘误。

---

**最终承诺口径：** 本项目以 100% 支持 MS-EMF 与约定范围内 MS-EMFPLUS 为工程目标；在全部记录、结构、语义、组合、跨平台和独立模块验收门禁通过之前，README 和版本说明必须如实标注部分支持，不得提前宣称完整实现。
