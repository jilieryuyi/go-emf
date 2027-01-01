# 批量渲染差异测试报告（D:\emf\emf 语料）

> 阶段定位：本报告先完成取证记录，随后按报告优先级**分阶段修改库源码、补测试并做多轮全量回归**。§1~§8 保留为 s1 基线（只测未改）的历史记录，其中的源码行号、状态数字与“修复方向”均指基线时刻；§9 起为各轮修复、回归结果与残留问题记录。取证与回归使用的批量工具与输出保留在仓库外目录 `D:\emf\_batch_harness\` 与 `D:\emf\_batch_out\`，如实记录于 §2.4，**未纳入本仓库**；仓库只保留本报告、源码与测试。
>
> 执行环境：Windows / Go 1.26.5 windows/amd64 / Python 3.15.2（Pillow 13.0.0、numpy 2.5.5）/ 库版本：当前工作区 `github.com/jilieryuyi/go-emf`（基线取证时间见 §2.4）

## 1. 测试目的与范围

用当前库将 `D:\emf\emf` 下的 EMF 逐个渲染为 PNG，与同目录一一对应的参考 PNG 做像素级对比，定位渲染差异并按可疑根因聚类，为后续修复排优先级。

- 语料：855 个 `.emf` 与 855 个 `.png`（文件名去扩展名一一对应），全部纳入测试。
- 命名：853 个带前缀 `emf-converter-main__src____fixtures____gdi__`（来自上游 `emf-converter-main` 测试夹具），另有 2 个 `sample-*`。参考 PNG 是上游夹具（第三方参考渲染器的输出，经 3x/4.5x 超采样后缩小），**不是 Windows GDI 实拍**。
- 参考 PNG 规格：全部 RGBA、DPI 95.99、gamma 0.45455；其中 3 个含非不透明 alpha（`gpx-rec-compositing-aa`、`gpx-rec-compositing`、`gpx-rec-tsgraphics`），其余 alpha 恒为 255。
- 未纳入：`D:\emf\emz-wmf`、`D:\emf\_visio` 等非 EMF 语料。`wmf-embedded-emf.recovered.emf` 属于 WMF 嵌入恢复样本，不在 MS-EMF 支持范围内，仅随批跑记录。

## 2. 测试方法

### 2.1 渲染调用链

```go
dev := emf.NewRasterDevice(maxW, maxH) // maxW/maxH = Header.Bounds 宽/高（≤0 时库内默认 2048）
e, err := emf.Parse(data, dev)         // DefaultParseOptions(): Strict=true, UnsupportedPolicy=UnsupportedWarn
err = e.Play()
img := dev.Image()                     // *image.Alpha → 实际为 *image.RGBA
```

- `scale = 1`：输出尺寸直接取 `Header.Bounds` 的宽高（如 419x299、159x99、304x208）。**没有走 `RenderToImage` 的 2x 超采样路径**。
- PNG 以 `png.BestSpeed` 写出；另用 `e.Diagnostics()`、`Inspect` 头信息、`Records` 直方图采集诊断与记录分布。
- 批量器对每个文件做 `recover()` 与 12 秒看门狗（goroutine 超时记为 `TIMEOUT: exceeded 12s` 并以 `-merge` 续跑）。

### 2.2 对比脚本（`compare.py`）

- 参考 PNG 先按 alpha 合成到白底并转 RGB（库输出 RGBA 全部 alpha=255，故不做合成）。
- 尺寸归一：855 个文件中参考图与库输出**无一相同尺寸**（参考/输出宽比 min 1.116、中位 3.019、max 5.373；高比 min 0.752、中位 3.030、max 4.742）。脚本将**参考图**用 LANCZOS 缩放到库输出尺寸（不放大库输出），再逐像素比较。
- 指标：
  - `meanAbs`：三通道绝对差均值；`maxAbs`：最大通道差；
  - `pixGt16 / pixGt48`：`max(|ΔR|,|ΔG|,|ΔB|) > 16 / > 48` 的像素数；`pixGt16Pct / pixGt48Pct` 为其占全图像素的比例；
  - 前景 = `min(R,G,B) < 250`；`fgIou = 交 / 并`，并记录参考/渲染前景包围盒与非白像素数。
- 状态判定：`identical`（gt16==0，即最大通道差≤16，并非严格逐字节 0）、`minor-diff`（gt48% < 2.0）、`major-diff`、`render-blank`（渲染全白而参考有前景）、`both-blank`、`parse-error`、`play-error`、`panic`（0 个）。

### 2.3 指标解读的局限

- 参考图是 3x/4.5x 渲染后缩小的结果，LANCZOS 重采样必然在边缘、细线和文字上引入抗锯齿差异；因此 gt16/gt48/meanAbs 应作为**相对差异与异常信号**，不是规范符合性判定。几何/填充面积、前景 IoU、空白与否、诊断与错误信息是更稳健的信号。
- 库没有按参考 DPI 或缩放倍率输出的接口，1x 直出是最接近的可用路径。
- 参考图的超采样并不覆盖所有图元（s13 后复核 `emfrec-floodfill`、`pattern-fill-rect-mono`、`pattern-fill-roundrect-mono` 时实测）：
  - **线宽**：参考中 width=0/1 的 cosmetic 笔描边只有 1 个 raw 像素宽（约 1/3 逻辑像素）且带抗锯齿，按逻辑像素中心抽样时细边框时有时无；库把这类笔描边画成 2 逻辑像素厚（见 §11.3）。
  - **单色图案（mono brush）**：参考的 1bpp 图案按 raw 设备分辨率绘制（8 raw px 周期≈2.67 逻辑 px、白点宽 2 raw px），再经 LANCZOS/BOX 降采样 3 倍后点阵被平均成灰阶斑驳；库按逻辑像素以 8 逻辑 px 周期平铺。两者在 `compare2.py` 的“把参考缩到输出尺寸”口径下无法逐像素对齐，参考前景面积会因灰阶被平均而偏大。
  - **参考自身瑕疵**：`pattern-fill-*-mono` 参考顶部条纹在 raw x=108..117 处有 1 raw px 的接缝相位异常，属第三方渲染器输出特性，不是库的差异。
  - 因此对含细笔描边或 mono/hatch 图案的样本，`compare2.py` 的 IoU/gt48 只能作粗信号；复核时改用“参考按 3x 整数块中心抽样到逻辑像素”口径（每 3x3 块取中心 raw 像素，对应库 1x 直出）并直接核对颜色直方图与记录语义。

### 2.4 复现方式与证据位置

- 批量工具（仓库外独立 Go 模块，`replace` 指向本仓库，**当前仍保留**在 `D:\emf\_batch_harness\`）：`main.go`、`go.mod`、`emfbatch.exe`、`emfbatch_check.exe`、`compare.py`、`compare2.py`、`viz2.py`、`vizstack.py`、`dump\`、`probe\`（子目录）与 `__pycache__\`；同目录还归档了 s13 的 `compare2_s13.csv`、`results_s13.json`、`run_s13.log`。早期取证用的若干一次性脚本（如单文件记录转储、诊断汇总类）在后续整理中未保留，不在磁盘上；最终口径以保留的 `main.go`/`compare.py`/`compare2.py`/`emfbatch.exe` 为准。
- 原始结果（仓库外目录，**当前仍保留**）：`D:\emf\_batch_out\` 的 `s12\`、`s12b\`、`s13\`（各 855 张 PNG）、`results_s12.json`、`results_s12b.json`、`run_s12.log`、`run_s12b.log`、`compare2_s12.csv`、`compare2_s12b.csv`，以及早期遗留的 `chk\`、`probe\`、`probe.json`、`viz\`、`viz2\`、`canvas_anom.txt`、`ff_dump.txt`、`hatch_view.txt`、`widen_dump.txt`、`dump_gdi__emfrec-path-abort.txt`、`dump_sample-clip-gdi.txt`。s13 的 `results_s13.json`、`run_s13.log`、`compare2_s13.csv` 归档在 `D:\emf\_batch_harness\`（与 `emfbatch.exe` 同目录）。全盘仅存 `compare2_s13.csv`、`_batch_out\compare2_s12.csv`、`_batch_out\compare2_s12b.csv` 三份对比 CSV。s1~s11 的逐轮输出在后续整理中已不在磁盘上，**§10 中 s1~s11 的历史数字保留自当时生成的报告与 CSV，无法再从磁盘逐行复算**；s12/s12b/s13 的每个数字均可由上述仍保留的 CSV 复核。所有仓库外产物均为取证保留，未纳入本仓库，语料目录 `D:\emf\emf` 与参考 PNG 均未改动；复核 s1~s11 需按下方命令重跑。
- s1 复跑命令（需先重建仓库外的 harness 与输出目录，见本节末尾）：

```powershell
cd D:\emf\_batch_harness
.\emfbatch.exe -scale 1 -write -out D:\emf\_batch_out\s1 -json D:\emf\_batch_out\results_s1.json -timeout 12 -log D:\emf\_batch_out\run.log
python compare.py D:\emf\_batch_out\results_s1.json D:\emf\_batch_out\s1 D:\emf\_batch_out\compare_s1.csv
```

- 单文件取证：s1 阶段曾用仓库外的 Python 脚本 `dump_plus1.py <emf全路径> [limit]`（EMF+ 记录）、`dump2.py <emf全路径> N`（GDI 记录及 ELLIPSE/BITBLT 参数）逐记录转储（文件名需带上述前缀，例如 `emf-converter-main__src____fixtures____gdi__gpx-rec-hatch-rotated.emf`）；这些脚本当前已不在磁盘上，其结论只保留在 §4 与本报告的历史记录中。

**修复阶段的回归补充（s2 起）**：

- 每轮修复后用同一批量器重跑全部 855 个文件：`.\emfbatch.exe -scale 1 -write -out D:\emf\_batch_out\sN -json D:\emf\_batch_out\results_sN.json -timeout 12 -log D:\emf\_batch_out\run_sN.log`，得到 `sN\*.png`、`results_sN.json`（每条含状态、错误/诊断、像素统计与 `renderMs`）与 `run_sN.log`。
- s1~s6 另用 `python compare.py D:\emf\_batch_out\results_sN.json D:\emf\_batch_out\sN D:\emf\_batch_out\compare_sN.csv` 生成原口径 CSV（参考图拉伸到输出尺寸）。
- s5 起新增 `compare2.py`（等比对齐口径）：先按宽度因子 `s = refW / outW` 把参考图 LANCZOS 缩放到 `(outW, round(refH/s))`（不放大输出、不再单独压扁高度），白底左上对齐，画布取两图高度并集（其余补白）后比较；CSV 在 `file,status,meanAbs,maxAbs,pixGt16,pixGt16Pct,pixGt48,pixGt48Pct,renderNonWhite,renderUnique,fgInt,fgUnion,fgIou,renderMs` 等原有列之外增加 `alignScale,refScaledW,refScaledH,canvasW,canvasH,refNonWhiteScaled,refFgBelowOut,refFgBBox,renderFgBBox` 等对齐证据列。命令：`python compare2.py D:\emf\_batch_out\results_sN.json D:\emf\_batch_out\sN D:\emf\_batch_out\compare2_sN.csv`。
- 因此 s5~s13 同时存在两族 CSV：**§10 的逐轮状态/指标以 s1~s4 的 `compare_sN.csv`、s5~s13 的 `compare2_sN.csv` 为主口径**；需要跨 s4→s5 比较时只用同一族的相邻两轮。两族仅对 4 个 pen 样本的状态分类不同（见 §11.4），其余 851 个状态一致，但同一文件的 `meanAbs` 等数值可因对齐方式不同而有差异，引用数值时必须注明轮次/口径。
- 当前 `compare2.py` 的分类判定先看前景（`min(R,G,B)<250`）：两者皆无前景→`both-blank`；仅渲染无→`render-blank`；仅参考无→`ref-blank`；有错误时依次为 `parse-error`/`play-error`/`panic`；否则 `gt48==0 && gt16==0`→`identical`；`pixGt48Pct < 0.05`→`near`（近似一致，不再落入 `major-diff`）；`pixGt48Pct < 2.0`→`minor-diff`；其余 `major-diff`。注意 `identical` 实际要求最大通道差 ≤16 的像素也为 0（文档 §2.2/§3.1 中“最大通道差≤16”是早期 `compare.py` 的旧措辞，以实际判定为准）。s12/s12b 保存的 CSV 状态只有 `major-diff 767 / render-blank 58 / minor-diff 28 / both-blank 1 / identical 1` 五档、未出现 `near`；s13 首次出现 `near` 1 个（`sample-clip-gdi`，`pixGt48Pct 0.0027`，s12b 时仍为 `major-diff`）。由于 s12/s12b 的 CSV 是历史快照，无法据此断定 `near` 分支是在哪一轮加入 `compare2.py` 的，只能确认当前脚本含该分支。
- s12/s12b/s13 复跑命令（产物当前保留）。**注意：当前代码即 s13 版本，重跑只能复现 s13；用当前代码重跑 s12/s12b 的命令会覆盖历史快照，且输出与当时的 `compare2_s12*.csv` 不再一致，如需保留取证快照不要对 `s12`/`s12b` 重新执行写入**：

```powershell
cd D:\emf\_batch_harness
.\emfbatch.exe -scale 1 -write -out D:\emf\_batch_out\s12  -json D:\emf\_batch_out\results_s12.json  -timeout 12 -log D:\emf\_batch_out\run_s12.log
.\emfbatch.exe -scale 1 -write -out D:\emf\_batch_out\s12b -json D:\emf\_batch_out\results_s12b.json -timeout 12 -log D:\emf\_batch_out\run_s12b.log
.\emfbatch.exe -scale 1 -write -out D:\emf\_batch_out\s13  -json D:\emf\_batch_out\results_s13.json  -timeout 12 -log D:\emf\_batch_out\run_s13.log
python compare2.py D:\emf\_batch_out\results_s12.json  D:\emf\_batch_out\s12  D:\emf\_batch_out\compare2_s12.csv
python compare2.py D:\emf\_batch_out\results_s12b.json D:\emf\_batch_out\s12b D:\emf\_batch_out\compare2_s12b.csv
python compare2.py D:\emf\_batch_out\results_s13.json  D:\emf\_batch_out\s13  D:\emf\_batch_harness\compare2_s13.csv
```

- `D:\emf\_batch_harness\` 与 `D:\emf\_batch_out\` 均为仓库外保留的取证产物（未纳入仓库、未删除）；`D:\emf\emf` 语料与参考 PNG 未改动。若需重跑须保证独立 harness 模块的 `replace` 指向当前仓库。`D:\emf\emf` 参考 PNG 的局限仍见 §2.3。

## 3. 总览结果

### 3.1 状态分布（855 个）

| 状态 | 数量 | 说明 |
|---|---:|---|
| major-diff | 597 | gt48% ≥ 2% |
| minor-diff | 24 | gt48% < 2%（其中 6 个 compat 与 5 个 text 属最接近参考的一档） |
| identical | 1 | 最大通道差≤16（`gpx-lin-preset5-huge.emf`，meanAbs 0.2569、maxAbs 2、IoU 1.0） |
| render-blank | 44 | 库输出全白，参考有前景 |
| both-blank | 1 | `codec-jpeg-12bit-playback.emf`，参考也非白 0 像素 |
| parse-error | 45 | `Parse` 失败 |
| play-error | 143 | 含 141 个 `cosmetic pen width must be 1`、1 个 `brush ColorRef.Reserved must be 0x00`、1 个 12s 超时 |
| panic | 0 | — |

- 成功出图 667 个（含 45 个全白）；其中参与像素对比的 622 个；失败 188 个（45 + 143）。
- 622 个出图样本的中位数：`fgIou 0.453`、`pixGt48% 23.335`、`pixGt16% 33.337`、`meanAbs 35.328`。`gt48% < 2%` 仅 25 个、`< 5%` 87 个；`IoU ≥ 0.9` 139 个、`≥ 0.8` 162 个；`IoU < 0.1` 58 个（text 20、gpx 13、textx 11、pen 8、compat 5、grad 1）。
- 整体渲染耗时合计 17574 ms，其中 `gpx-rec-hatch-rotated.emf` 一项就占 12000 ms（超时）；EMF 总字节 16.70 MB。
- `major-diff` 的 gt48% 中位 25.45。前景面积比（渲染/参考）中位 1.003；`< 0.25` 的 5 个、`> 2.0` 的 205 个（多为渐变/纹理类画出了大面积背景色而参考中是白色/浅色）。

### 3.2 按类别汇总

中位 IoU/gt48%/meanAbs 仅对有前景的出图样本计算；`ident/bblank/minor/major/rblank/playE/parseE` 为对应状态数量。

| 类别 | n | ident | bblank | minor | major | rblank | playE | parseE | 中位 IoU | 中位 gt48% | 中位 meanAbs |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| compat | 262 | 0 | 0 | 6 | 94 | 24 | 114 | 24 | 0.599 | 6.651 | 6.531 |
| plus | 149 | 0 | 0 | 0 | 149 | 0 | 0 | 0 | 0.453 | 38.867 | 64.118 |
| gpx | 116 | 1 | 0 | 2 | 106 | 6 | 1 | 0 | 0.494 | 22.322 | 27.024 |
| emfrec | 92 | 0 | 0 | 0 | 77 | 0 | 6 | 9 | 0.446 | 64.496 | 66.766 |
| textx | 62 | 0 | 0 | 0 | 62 | 0 | 0 | 0 | 0.158 | 19.918 | 43.771 |
| grad | 52 | 0 | 0 | 0 | 40 | 12 | 0 | 0 | 0.897 | 68.074 | 52.818 |
| pen | 33 | 0 | 0 | 8 | 17 | 0 | 0 | 8 | 0.381 | 3.183 | 8.810 |
| text | 20 | 0 | 0 | 5 | 15 | 0 | 0 | 0 | 0.003 | 3.033 | 6.798 |
| raster | 19 | 0 | 0 | 0 | 4 | 0 | 11 | 4 | 0.934 | 31.159 | 34.844 |
| emf | 16 | 0 | 0 | 3 | 3 | 0 | 10 | 0 | 0.953 | 3.268 | 4.453 |
| rop3 | 9 | 0 | 0 | 0 | 9 | 0 | 0 | 0 | 0.925 | 66.650 | 75.571 |
| rotate | 6 | 0 | 0 | 0 | 6 | 0 | 0 | 0 | 0.956 | 20.570 | 18.246 |
| pattern | 5 | 0 | 0 | 0 | 5 | 0 | 0 | 0 | 0.980 | 61.172 | 48.658 |
| codec | 4 | 0 | 1 | 0 | 1 | 2 | 0 | 0 | 1.000 | 19.022 | 20.526 |
| effect | 2 | 0 | 0 | 0 | 2 | 0 | 0 | 0 | 0.469 | 69.319 | 97.816 |
| rop2 | 2 | 0 | 0 | 0 | 2 | 0 | 0 | 0 | 0.951 | 13.667 | 15.184 |
| textpb | 2 | 0 | 0 | 0 | 2 | 0 | 0 | 0 | 0.130 | 26.217 | 62.481 |
| image | 1 | 0 | 0 | 0 | 1 | 0 | 0 | 0 | 0.950 | 16.665 | 12.197 |
| skew | 1 | 0 | 0 | 0 | 1 | 0 | 0 | 0 | 0.959 | 30.852 | 30.422 |
| texture | 1 | 0 | 0 | 0 | 1 | 0 | 0 | 0 | 1.000 | 22.387 | 12.766 |
| wmf | 1 | 0 | 0 | 0 | 0 | 0 | 1 | 0 | - | - | - |

> 类别划分按文件名前缀/来源（`plus-effect-*` 归入 plus，`text-escapement-playback__*` 归入 text）。`grad` 的中位数仅对 40 个 major-diff 出图样本计算。

### 3.3 诊断信息（`e.Diagnostics()`）

172 个文件共产生 1261 条诊断，其余成功回放的差异均为**静默近似**（无任何诊断）：

| 诊断消息 | 条数 | 文件数 | 文件 |
|---|---:|---:|---|
| `EmfPlusDrawImagePoints effect flag set without serialized effect` | 1210 | 149 | effect 类 654（`effect-blur-expanded` 504、`effect-blur-narrow` 150）、plus 类 556（149 个 `plus-*` 中 147 个） |
| `unable to decode EMF+ object type 3`（Path） | 20 | 4 | `gpx-clippath-winding`、`gpx-fillpath-winding`、`gpx-pen-inset-multiwind-aa`、`gpx-pen-inset-multiwind-aliased` |
| `unable to decode EMF+ object type 2`（Pen/自定义线帽） | 14 | 2 | `gpx-rec-customcap`、`gpx-rec-customcap-aa` |
| `unable to decode EMF+ object type 1`（渐变画刷） | 12 | 12 | `grad-path-focus-{rect?,ellipse,triangle}-{0-50,100-25,25-100,50-0}` 共 12 个（`0-50` 等 4 个为默认矩形） |
| `unable to decode EMF+ object type 5`（Image/JPEG） | 3 | 3 | `codec-jpeg-12bit-playback`、`codec-jpeg-arith-prog-420-dri2-playback`、`codec-jpeg-arithmetic-playback`（均全白） |
| `REALIZEPALETTE device palette mapping is not implemented` | 1 | 1 | `emfrec-palette-dib.emf`（#339，major-diff） |
| `SELECTCLIPPATH requires non-rectangular path region geometry; not implemented` | 1 | 1 | `sample-clip-gdi.emf`（major-diff） |

## 4. 缺陷清单（按严重度）

以下每条给出：现象、样例、报错/关键指标、原始记录取证、源码位置、影响范围、修复方向。源码行号基于当前工作区，均经阅读核对；取证用独立最小解析器读取原始 EMF 字节，不依赖库自身实现。

### P0 —— 回放阶段卡死 / 内存指数膨胀（阻断）

**现象**：`gpx-rec-hatch-rotated.emf` 回放永不返回；首次批跑时进程 CPU 持续满载约 6 分钟、WorkingSet 涨到约 9.4 GB，只能强杀。看门狗 12s 记 `TIMEOUT: exceeded 12s`。无 panic、无诊断输出。

**栈证据**（`hang_goroutines.txt` / `hang_stack.txt`）：goroutine 1 处于 `[runnable]`，栈为成百上千层重复的
`github.com/jilieryuyi/go-emf.(*plusState).clone ... emfplus_types.go:803`，上层经 `(*EMF).playEMFPlusRecord` ← `playEMFPlus` ← `playComment`（EMR_COMMENT type 0x46，EMF+ record type 70）。

**原始记录取证**（`hatch_rotated_plus.txt`）：文件 EMF+ 记录共 324 条：Header、SetPageTransform(0x4030 flags=2)、FillRects（白底）、SetAntiAliasMode(0x401E flags=9)、SetRenderingOrigin(0x401D)，随后是 **53 组顺序重复**：

```
Save(0x4025) → TranslateWorldTransform(0x402D) → RotateWorldTransform(0x402F)
→ Object(0x4008, objType=4098=0x1002 EmfPlusBrush, flags 0x0100+i)
→ FillEllipse(0x400E) → Restore(0x4026)
```

末尾 EndOfFile。**没有 BeginContainer/EndContainer，Save 最大深度只有 1**（每组 Restore 后回到深度 0）。因此根因与容器无关，也不是深嵌套。

**修正后的根因分析（关键）**：`plusRestore`（[emfplus_play.go](/D:/github/go-emf/emfplus_play.go:466)）对栈索引的语义处理有问题：

- 注释称 `StackIndex is a 1-based index into the save stack`，并令 `idx := level - 1`、越界时直接 `return` 静默忽略。但实测语料中该载荷以 `0` 为主：全量统计 EMF+ Restore 记录的 4 字节载荷，`0` 出现 54 次、`1` 出现 2 次；`gpx-rec-hatch-rotated.emf` 的 53 条 Restore 全是 `0`，`gpx-rec-save-restore.emf` 的序列为 `Save(0), Save(1), Restore(1), Save(1), Restore(0)`，`gpx-rec-tsclip-state.emf` 为 `Save(1), Restore(1)`（同文件 Save 的 4 字节载荷亦为 0 或 1）。也就是说 `Restore(0)` 在真实夹具里是常规写法，而当前 `idx := level - 1` 把它算成 -1 后静默丢弃。载荷究竟是 0 基索引、还是 1 基但 0 表示“顶层”，需对照 MS-EMFPLUS 2.3.7.4 与 GDI 行为再确认；但无论采用哪种约定，“越界即静默忽略且不设上限”都是缺陷。
- 一旦 Restore 被忽略，`p.saves` 只增不减；下一次 `Save` 执行 `p.saves = append(p.saves, p.clone())`（[emfplus_play.go:229](/D:/github/go-emf/emfplus_play.go:229)），而 `clone()`（[emfplus_types.go:796](/D:/github/go-emf/emfplus_types.go:796)）会**递归深拷贝 `saves` 与 `containers` 中每个状态的 `saves/containers`**。第 i 次 Save 入栈的快照自身又含有 i 个更深层的嵌套快照，于是克隆一个栈长为 L 的状态的代价 W(L) 满足 W(L) = 1 + Σ_{i<L} W(i) ≈ 2^L：53 轮后是指数级拷贝量与内存占用，表现为 CPU 满载的 runnable 循环（与栈转储里成百上千层 `(*plusState).clone` 一致），最终内存爆炸。这也解释了为何 `gpx-rec-save-restore.emf` 没卡死（3 次 Save，其中 `Restore(1)` 恰好命中 `idx=0` 把栈清空）但结果仍 major-diff（IoU 0.5779）：`Restore(0)` 同样被丢弃了。
- `plusRestore` 的回写方式（[emfplus_play.go:477-485](/D:/github/go-emf/emfplus_play.go:477)）是 `saved := p.saves[idx]; saves := p.saves[:idx]; ...; *p = saved; ...; p.saves = saves`：用“Save 当时的整份状态快照（含其自带的 `saves`/`containers` 拷贝）”覆盖当前状态，再仅靠 `[:idx]` 截断。这让栈的正确性完全依赖索引算术命中；任何一次未命中都会留下多余元素，并被后续 `clone()` 的递归拷贝放大。根因是**状态快照与保存栈的数据结构耦合**，加之索引语义与语料不符、越界无保护。

**源码位置**：
- [emfplus_play.go:466](/D:/github/go-emf/emfplus_play.go:466) `plusRestore`（471 行 1-based 注释、473 `idx := level - 1`、474–476 越界静默返回、477–478 取快照与截断、482–485 回写）；
- [emfplus_play.go:229](/D:/github/go-emf/emfplus_play.go:229) `EmfPlusRecordTypeSave`；
- [emfplus_types.go:796](/D:/github/go-emf/emfplus_types.go:796) `clone()`（803 行递归 `saves`，810 行递归 `containers.state`）。

**影响**：至少 1 个文件直接阻断批处理（首次运行 CPU 满载约 6 分钟、WorkingSet ≈9.4 GB）；任何含数十次“Restore 未命中”的 Save 序列都会走上指数膨胀。`gpx-rec-save-restore.emf`、`gpx-rec-tsclip-state.emf`（含 Save/Restore 的裁剪状态）结果也明显错误（后者 IoU 0.3729、gt48 75.38%、渲染前景 14951 vs 参考 5683）。

**修复方向**：
1. 对照 MS-EMFPLUS 2.3.7.4 确认 Restore 载荷的索引基准（0 基，或 1 基且 0 表示顶层），按实测语料 `Save(0)/Save(1)`、`Restore(0)/Restore(1)` 验证；至少保证 `Restore(0)` 不会让栈无界增长，越界时有明确语义（如恢复到最近一次保存）并在 Strict 模式下可诊断。
2. `clone()` 不应递归复制 `saves`/`containers`：Save 快照只需要当前绘制状态（world、clip、画笔/画刷索引、混合模式、坐标原点等），把 `n.saves = nil; n.containers = nil` 即可从根源打破自扩张式膨胀；若确实需要保留外层栈，应改为共享只读或显式扁平拷贝，绝不能递归。
3. 加防御：`saves` 深度上限或状态拷贝预算；连续 N 次 Save/Restore 循环的回归测试（含 Restore(0)），断言耗时与内存有界，且旋转阴影填充输出与 `gpx-rec-hatch.emf`/`gpx-rec-hatch-origin.emf` 同量级。
4. 顺带核对 `restoreFromContainer`（[emfplus_play.go:536](/D:/github/go-emf/emfplus_play.go:536)）对 `saves`/`containers` 的保留语义是否与规范一致。

> 注：现有单测 `emfplus_play_test.go:395 TestPlayPlusSaveRestoreAndContainers` 是手动 append clone 构造，未覆盖连续多轮 Save/Restore 与 Restore(0)，所以未能暴露该问题。

### P1 —— 严格校验误拒合法/常见写法（整文件无法解析或回放）

#### P1-1 Cosmetic `EMR_CREATEPEN` 宽度为 0 被拒绝（141 个文件 play-error，占全语料 16.5%）

- **报错原文**：`emf: emf: invalid metafile at offset N (record #M, type 38): cosmetic pen width must be 1`。
- **来源分布**：compat 114（如 `compat-ellipses-mx-r107-cosmetic`，offset 284）、raster 11（`raster-arcs`、`raster-ellipses-sizes`、`raster-lines-fractional` 等）、emf 10（`emf-insideframe-arc/chord/ellipse/pie` 等）、emfrec 5（`emfrec-floodfill`、`emfrec-path-abort`、`emfrec-polydraw16`、`emfrec-polydraw32`、`emfrec-polypolyline16`）、wmf 1（`wmf-embedded-emf.recovered.emf`）。
- **原始记录取证**：`compat-ellipses-mx-r107-cosmetic.emf` 第 7 条 offset 284 为 `EMR_CREATEPEN ih=1 style=0x0 width=(0,0) colorRef=0x00202020`；同族 `-dot` 变体为 `style=0x2 width=(1,0)` 可正常回放。也就是说真实 GDI 产出的夹具用 `width=0` 表示 cosmetic 画笔（MS-EMF §2.2.19：cosmetic pen 宽度应为 1 设备单位、该字段可忽略）。
- **源码位置**：[records_play_objects.go:105-107](/D:/github/go-emf/records_play_objects.go:105) `if !geometric && rawWidth != 1 { return ... }`（112–115 行 `width := float64(rawWidth); if !geometric { width = 1 }` 本就会归一为 1）；同检查还在 [records_play.go:779-781](/D:/github/go-emf/records_play.go:779) 的 `playExtCreatePen`（结构校验 `:712` 调 `dibRecordVariableDataError`）。而 `playCreatePen`（[records_play.go:671](/D:/github/go-emf/records_play.go:671)，宽度读取在 `:678`）对 cosmetic 宽度未做“必须为 1”的拒绝，行为不一致。
- **修复方向**：`!geometric` 时把宽度 0（乃至任意非 1 值）一律归一为 1，不返回错误；`geometric` 时保留宽度校验。同步 `RenderToImage`/`Decode` 路径与 `playExtCreatePen`。改完后预计约 130+ 个文件（除 WMF 外）至少能进入渲染阶段，需回归确认。

#### P1-2 `EMR_EXTCREATEPEN` 空 DIB 用“offset=记录长度、size=0”编码被拒绝（40 个 parse-error）

- **报错原文**：`emf: emf: invalid metafile at offset N (record #M, type 95): DIB header offset and size must both be zero or nonzero`。
- **来源分布**：compat 24（`compat-playback-id-geo5`、`compat-playback-id-geosq9`、`*-geo5/geosq9`）、pen 8（`pen-axis-scale-1x4-w4/w8`、`pen-axis-scale-2x3-w4` 等 `pen-axis-scale-*`）、emfrec 4（`emfrec-anglearc`、`emfrec-path-flatten`、`emfrec-path-widen-outline` 等）、raster 4（`raster-dash-cosmetic`、`raster-dash-geometric`、`raster-wide-extra` 等）。
- **原始记录取证**：`compat-playback-id-geo5.emf` #6 offset 264：`EXTCREATEPEN size=56 ih=1 offBmi=56 cbBmi=0 offBits=56 cbBits=0 style=0x10000(PS_GEOMETRIC|PS_SOLID) width=(5,0) brushStyle=0 hatch=0 colorRef=0`；`pen-axis-scale-1x4-w4.emf` #8 offset 336 同为 `size=56 offBmi=56 cbBmi=0 offBits=56 cbBits=0 style=0x10000 width=(4,0)`，另有 `style=0x11000/0x12000/0x10100/0x11100` 等几何样式。offset 恰等于记录长度（指向记录末尾、无实际 DIB），是 Windows 常见编码。
- **源码位置**：[emf.go:384-389](/D:/github/go-emf/emf.go:384) `recordDataRange` 的 `if (off == 0) != (size == 0)` 校验先于 `if size == 0 { return 0, 0, "" }` 快捷返回（390 行才做范围/对齐校验）；调用链见 `dibRecordVariableDataError`（[emf.go:375](/D:/github/go-emf/emf.go:375)，EMR_EXTCREATEPEN 分支 :385）和 `playExtCreatePen`（[records_play.go:712](/D:/github/go-emf/records_play.go:712)）。
- **修复方向**：`size == 0` 时直接视为无数据、忽略 offset（或至少允许 `off == len(rec)`）；仅在 `size > 0` 时校验 offset 非零、4 字节对齐、范围与 `off+size ≤ len(data)`。注意 `off==0 && size>0` 仍应报错。

#### P1-3 调色板索引/调色板 RGB 画刷被误判为非法 `ColorRef.Reserved`（1 个文件 play-error，影响调色板类特性）

- **报错原文**：`invalid metafile at offset 11960 (record #373, type 39): brush ColorRef.Reserved must be 0x00`（`emfrec-palette-index.emf`，EMR_CREATEBRUSHINDIRECT）。
- **源码位置**：[records_play_objects.go:79-81](/D:/github/go-emf/records_play_objects.go:79)（`BS_SOLID/BS_HATCHED` 分支 `if color.Reserved != 0`）；CREATEPEN 分支 [records_play_objects.go:108-110](/D:/github/go-emf/records_play_objects.go:108) 同检查。
- **分析**：ColorRef 最高字节 `0x00`=RGB、`0x01`=PALETTEINDEX、`0x02`=PALETTERGB 是合法颜色用法（该文件含 `EMR_CREATEPALETTE`、`EMR_SETPALETTEENTRIES`、`EMR_RESIZEPALETTE`、`EMR_REALIZEPALETTE` 与大量 PALETTEINDEX 颜色）。库把 0x01/0x02 当作保留位非法直接拒绝回放。
- **关联诊断**：`emfrec-palette-dib.emf`（可出图，major-diff，IoU 0.9516、gt48 29.67%、meanAbs 32.25）报 `REALIZEPALETTE device palette mapping is not implemented`（#339 type 52），说明调色板映射未被消费，DIB/调色板索引颜色会偏差。
- **修复方向**：区分 `Reserved` 0x00/0x01/0x02；PALETTEINDEX/PALETTERGB 按当前已实现调色板解析为 RGB，其余值才报错。实现 `REALIZEPALETTE`（或至少记录诊断）并补调色板索引颜色回归样例。

### P2 —— 功能缺失或渲染逻辑错误

#### P2-1 区域记录 Bounds 严格包含校验拒收 5 个文件（parse-error）

- **报错原文**：`emf: emf: invalid metafile at offset N (record #M, type 71/72/73): region record Bounds do not enclose the non-empty RegionData`。
- **样例**：`emfrec-fillrgn-scaled`（offset 10896 #341 type 71）、`emfrec-fillrgn`（14052 #438 type 71）、`emfrec-framergn`（14064 #439 type 72）、`emfrec-invertrgn`（9708 #302 type 73）、`emfrec-paintrgn`。
- **源码位置**：[region_ops.go:83](/D:/github/go-emf/region_ops.go:83)。
- **分析**：这些夹具多为缩放/变换坐标（`-scaled`）或对区域做帧/反色/填充操作；解析阶段因 Bounds 与 RegionData 的非空点不完全包含而直接拒绝整个文件。原始记录的 Bounds/RegionData 逐字段尚未核对，需确认规范是否强制严格包含（Bounds 允许是保守上界或在世界变换前的值）。
- **修复方向**：对照 MS-EMF RECTL 区域记录语义核对样本；若不要求严格包含，改为以并集/放宽容差计算包围盒，必要时产出诊断而非致命错误。

#### P2-2 负（镜像）视口范围下几何丢失：24 个 compat 全白 + 48 个负范围样本明显偏差

- **现象**：24 个 `compat-ellipses-{mx,mxy,my}-r{12,r34,r43,r107}-{null,dot}.emf` 输出全白（419x299，uniqueColors=1，`renderNonBlank` 0），而参考缩放后非白约 1.6 万–29 万像素（dot 类少、null 类多）；gt48% 3%–20%、meanAbs 4.2–17.5、IoU 0。`NewRasterDevice+Play`、`RenderToImage`、`Decode` 路径均全白，排除单一路径问题。
- **原始记录取证**：记录流为 `HEADER → BITBLT(dest 0,0,419,299 rop 0x1A4) → SETMAPMODE 8 → SETWINDOWEXTEX (n,n) → SETVIEWPORTEXTEX (-k,k) → SETWINDOWORGEX (0,0) → SETVIEWPORTORGEX (420,0) → SELECTOBJECT stock → CREATEBRUSHINDIRECT ih=1 style=0 colorRef=0x0060a0f0(null) 或 CREATEPEN ih=1 style=0x2 width=(1,0) colorRef=0x00202020(dot) → SELECTOBJECT 1 → 315×ELLIPSE(包围盒左右颠倒，如 (16,3)-(4,13)) → … → SELECTOBJECT stock → DELETEOBJECT → EOF`。
- **关联**：另有 48 个负视口范围 compat 文件能出图但多为 major-diff，部分 IoU 低至 0.36–0.5（如 `compat-playback-mx-id-null`：vpExt (-1,1)，渲染非白 8072 vs 参考缩放 15362，IoU 0.5029）；最差 `compat-rects-r12o-dot` IoU 0.0797、gt48 20.89%。相同记录但视口范围为正的 `compat-playback-*-null` 6 个文件是 compat 中最好的（minor-diff，IoU 0.8995–0.9222，meanAbs 0.88–1.27）。
- **分析**：`SETVIEWPORTEXTEX` 负值是合法的坐标映射（水平镜像），配合 ELLIPSE 反向包围盒（left>right）。纯 ELLIPSE + 全镜像场景完全无输出、含其它图元的部分丢失，指向世界/窗口→视口坐标变换对负范围或反向矩形的处理缺陷（如规范化包围盒时交换失败、镜像后被裁剪到设备外、或椭圆路径方向/退化）。尚未定位到具体函数。
- **修复方向**：检查窗口-视口映射（含 extents 符号）与矩形/椭圆/线段的坐标规范化；对 `SETVIEWPORTEXTEX/SETWINDOWEXTEX` 为负的情况加单测；以这 72 个 compat 文件为回归集。

#### P2-3 EMF+ 渐变画刷颜色/填充严重失真（grad 40 个出图全为 major-diff，中位 gt48 68.07%）

- 典型证据（指标为渲染 vs 参考）：
  - `gpx-lin-sigma.emf`：159x99，渲染均值 RGB (207.6,198.9,165.1) vs 参考 (153.4,134.6,58.3)；中心 (218,213,222) vs (206,192,32)；maxAbs 245，pixGt48 100%（全部像素差 >48），但 IoU 0.9564、meanAbs 78.58。整幅渐变泛白偏灰，颜色插值/混合错误（含 sigma 参数的渐变插值）。
  - `gpx-lin-gamma.emf`：IoU 1.0、非白像素数完全相同（15741），但中心 (69,39,177) vs 参考 (116,51,217)、均值偏暗，gt48 37.08%、meanAbs 27.31 → 渐变 gamma 校正未实现/错误。
  - `grad-linear-a30-flipx`：IoU 1.0，中心 (89,147,48) vs 参考 (62,136,53)，gt48 12.65%、meanAbs 12.94 → 有系统性色偏（含角度翻转渐变）。
  - `grad-linear-h-flipy` / `grad-linear-h-tile`：IoU 1.0，gt48 ≈13.1%–13.3%、meanAbs ≈17.4–17.6。
  - `grad-path-rect-blend-clamp.emf`：渲染均值 (130.5,19.7,73.3) vs 参考 (241.4,229.1,232.0)，中心 (120,0,60) vs (255,255,255)，IoU 0.117、gt48 98.95%、meanAbs 185.86、maxAbs 255 → 参考为白色/浅色的区域被画成深色渐变，路径渐变混合模式/夹紧（blend/clamp）方向或颜色完全相反。
  - `grad-path-ellipse-clamp`（面积比 11.3，IoU 0.0882，gt48 91.81%，meanAbs 148.13，渲染非白 15741 vs 参考 1389）、`grad-path-triangle-clamp`（IoU 0.1049，gt48 90.46%）、`grad-path-focus-triangle-50-50`（IoU 0.1083，gt48 96.64%，meanAbs 216.88）。渲染把整张画布填满路径渐变颜色而参考只在路径内着色 → 路径渐变未按路径裁剪/边界外处理错误。
  - 12 个 `grad-path-focus-{0-50,100-25,25-100,50-0}`（含 `-ellipse-`、`-triangle-` 变体）整图空白，见 P2-4。
- **修复方向**：优先核查路径渐变（颜色插值空间、focus 比例、wrap/clamp 模式、按路径边界裁剪）、线性渐变的 gamma/sigma 校正、翻转/角度变换以及颜色混合/预乘 alpha。以 IoU=1.0 的 `gpx-lin-gamma`、`grad-linear-a30-flipx` 为纯颜色问题的回归基准。

#### P2-4 EMF+ 对象类型未解码（type 1/2/3/5）

| 对象类型 | 诊断 | 影响文件 | 现象 |
|---|---|---|---|
| type 1 渐变画刷（PathGradient） | `unable to decode EMF+ object type 1` | 12 个 `grad-path-focus-*` | 99x79 全白（`renderNonWhite` 0），参考非白 1.6 万–4.3 万（缩放后） |
| type 2 Pen/自定义线帽 | `unable to decode EMF+ object type 2` | `gpx-rec-customcap`、`-aa` | 输出 194x125/… vs 参考 480x300；渲染非白 485 vs 参考 3845（面积比约 0.124–0.126），IoU 0.0078–0.0079，gt48 约 16.1% |
| type 3 Path | `unable to decode EMF+ object type 3` | `gpx-fillpath-winding`（全白，参考非白 32705）、`gpx-pen-inset-multiwind-aa`（全白，参考 501583）、`gpx-pen-inset-multiwind-aliased`（全白，参考 487889）、`gpx-clippath-winding`（major-diff） | 路径对象未解析导致填充/描边/裁剪整块缺失 |
| type 5 Image/JPEG | `unable to decode EMF+ object type 5` | `codec-jpeg-arith-prog-420-dri2-playback`、`codec-jpeg-arithmetic-playback`（均全白，参考非白 396511）、`codec-jpeg-12bit-playback`（参考也为空 → both-blank） | EMF+ Image 中算术编码/渐进 JPEG 未解码 |

另有无诊断但整图空白者需另查：`gpx-metafile-scaled`（参考非白缩放后 55382）、`gpx-rec-fillregion-aa`、`gpx-rec-fillregion`（参考非白 48356）。这三个文件不在上述诊断列表中，可能走了 GDI 回退或不同特性，待取证。

#### P2-5 EMF+ 效果（Effect）未实现（effect 2 个 + plus 147 个带诊断文件）

- `effect-blur-expanded.emf`：输出 63x63 vs 参考 285x285，meanAbs 120.29、gt48 90.50%、IoU 0.4659、maxAbs 255、渲染非白 3969 vs 参考 1849；504 条 `EmfPlusDrawImagePoints effect flag set without serialized effect` 诊断。
- `effect-blur-narrow.emf`：输出 37x37 vs 参考 144x144，meanAbs 75.34、gt48 48.14%、IoU 0.4729；150 条诊断。
- `plus-*` 149 个文件全部 major-diff（中位 IoU 0.453、gt48 38.87%、meanAbs 64.12），147 个带上述诊断；例如 `plus-effect-hsl-h0-s0-l50`（304x208，渲染均值 (220,225,230) vs 参考 (239,241,244)，IoU 0.3347、gt48 18.63%、渲染非白 51288 vs 参考 24197）、`plus-effect-blur-r3-scale2`（IoU 0.3846、gt48 40.43%）、`plus-only-effect-blur-r3-scale2`（IoU 0.3772、gt48 41.14%）。
- **分析**：模糊、HSL 调整、Brightness/Contrast 等 EMF+ 效果链未实现；`expanded` 还涉及效果扩边改变输出尺寸（63 vs 285、37 vs 144），输出边界取成了未扩边尺寸。诊断只提示“无序列化效果数据”，但渲染完全忽略效果。
- **修复方向**：补齐效果数据解析与像素效果（至少 Gaussian blur、HSL、Brightness/Contrast），并在计算输出尺寸时计入效果扩边（Padding）；对 `plus-*` 全量回归。

#### P2-6 半透明/alpha 合成与 TS Graphics：`gpx-rec-tsgraphics.emf` 几何严重错误

- 全语料 667 个输出 PNG 的 alpha 恒为 255，库不具备半透明输出；参考中 3 个非不透明文件均含半透明像素（另有 45 个全白渲染中 `alphaVals` 需另看，但参考 PNG 中仅这 3 个含 alpha≠255）。
- `gpx-rec-compositing` / `gpx-rec-compositing-aa`：参考含 alpha=0 与 alpha=128 像素（如 raw RGB #c72727 @128 合成到白底 ≈ #e39393，(30,160,61) 等），合成白底后主色与渲染基本一致（#282828 等），IoU 0.9058 / 0.9027，但 gt48 17.53% / 18.23%、meanAbs 24.37 / 25.37、maxAbs 215、渲染非白 11457 vs 参考缩放 12000/11961 → 差异来自 EMF+ `SetCompositingMode`（SourceOver/SourceCopy）与抗锯齿/半透明合成未建模。
- `gpx-rec-tsgraphics.emf`（含 EMF+ `SetTSGraphics 0x4039` 记录，并大量使用压缩 EMF+ 记录标志 0x8000/0xC000：如 FillEllipse flags 0x8000 压缩坐标、FillRects flags 0xC000）：参考缩放后前景 1737 px、bbox (7,1)-(61,91)；渲染前景 5653 px、bbox (22,18)-(131,99)，画出明显更大（约 3.25 倍面积）且位置偏移的多个红色圆盘并溢出到底部。IoU 仅 0.0917、gt48 39.04%、meanAbs 56.93、maxAbs 255。渲染颜色 (192,48,48) 与 (143,191,159)（后者恰为参考绿 #1f7f3f α128 合成白底色，说明颜色路径部分正确），但尺寸/位置/数量错误。
- **源码位置**：[emfplus_play.go:552](/D:/github/go-emf/emfplus_play.go:552) `plusSetTSGraphics`，以及 [emfplus_play.go:466](/D:/github/go-emf/emfplus_play.go:466) 附近的 Restore 状态恢复。
- **分析**：高度怀疑压缩 EMF+ 记录（C 标志/压缩坐标）解码、TS Graphics（文本/线条/填充渲染模式、DPI、原点）状态或世界变换/裁剪处理错误。是真实几何 bug，不只是抗锯齿差异。
- **源码线索**：TS 图形状态入口 `plusSetTSGraphics` 在 [emfplus_play.go:552](/D:/github/go-emf/emfplus_play.go:552)；压缩记录解码路径待逐条 dump 后核对。
- **修复方向**：逐记录 dump `gpx-rec-tsgraphics.emf` 并与渲染中间状态核对，重点检查 0x8000/0xC000 压缩点解码与 `plusSetTSGraphics`；实现 `SetCompositingMode` 的 SourceCopy/SourceOver；输出层支持保留 alpha 或至少与参考一样在白底合成时建模半透明。

#### P2-7 EMF+ 相对坐标、容器、裁剪与曲线类 gpx 样本大面积错误

- `gpx-rec-relative.emf`（EMF+ 相对坐标压缩的 DrawLines/DrawBeziers/DrawClosedCurve/FillClosedCurve/FillPolygon）：输出 159x99，渲染非白仅 97 vs 参考 3862（面积比 0.025），IoU 0.0028，bbox 渲染 (65,0)-(159,26) vs 参考 (0,4)-(156,96)，gt48 20.24%、meanAbs 27.02 → 相对坐标记录解码/渲染基本失效，只画出了一个很小的碎片。
- `gpx-rec-container.emf`（含 BeginContainer/EndContainer、SetClipRect、FillEllipse 相对坐标）：输出 209x399（Bounds 为 0,-55,209,344）vs 参考 480x300，渲染非白 1451 vs 参考 21255（面积比 0.068），IoU 0.0452，gt48 25.66% → 容器状态恢复/裁剪/相对坐标存在严重问题。同族 `gpx-rec-container-page.emf` 也出现 BeginContainer/EndContainer 序列，待单列核对。
- `gpx-rec-tsclip.emf`：渲染非白 13266 vs 参考 329（面积比 40.3），IoU 0.0248、gt48 82.67%、meanAbs 118.08 → 裁剪完全未生效，画出了应被裁剪的部分。`gpx-rec-tsclip-state.emf`（Save(1)/Restore(1) + SetTSGraphics 相关状态）：渲染非白 14951 vs 参考 5683，IoU 0.3729、gt48 75.38% → 状态保存/恢复或裁剪状态错误。
- `gpx-rec-curve-aa.emf`：IoU 0.0658、gt48 14.91%、渲染非白 1390 vs 参考 3177。
- **修复方向**：优先核对 EMF+ 相对坐标压缩格式（每点相对前一坐标）解码；容器（世界变换 dst→src 映射、恢复对象/裁剪状态）；裁剪区域（ClipRect/ClipPath/TS clip 与恢复后 clip 的生效范围）。

#### P2-8 文本字形、抗锯齿模式与布局（text 20、textx 62、textpb 2 全部 major-diff）

- `text`：20 个全部 major-diff（中位 IoU 0.003、gt48 3.03%、meanAbs 6.80）。`text-escapement-playback__text-escpb-{arial,couriernew,segoeui,tahoma,timesnewroman}-{12,16,20,36}`：输出如 523x3452 vs 参考 1683x10503（尺寸本身即不同），渲染非白 13688 vs 参考缩放 16918（面积相近）但 IoU 仅 0.0007–0.094；12pt 的 5 个因笔画占比小落在 minor-diff（gt48 1.26%–1.47%），较大字号（如 36pt）gt48 约 10.4%、meanAbs 约 24.6，IoU 0.09 左右 → 字形与字形位置/旋转（escapement）完全不同，而非单纯抗锯齿。
- `textx`：62 个全部 major-diff，中位 IoU 0.158、gt48 19.92%、meanAbs 43.77。`textx-opaque-aa`/`textx-opaque-mono`：IoU 0.9075/0.9074，但 gt48 35.36%/35.31%、meanAbs 41.51/41.46，中心渲染为黑而参考 (255,250,183)，渲染均值 (125,121,117) vs 参考 (134,130,120) → 不透明文本颜色/背景混合差异。`textx-plus-antialias`（IoU 0.0427，gt48 17.43%，渲染非白 2510 vs 参考 1620）、`textx-plus-singlebit`（IoU 0.0437，渲染非白 2510 vs 1643）、`textx-escapement-aa`（IoU 0.0443）→ EMF+ 文本的抗锯齿模式、单色网格适配（grid fit）与 ClearType 提示几乎未实现，字形形状/宽度明显偏离。
- `textpb`：`textpb-segoeui-em-q3`（IoU 0.1451、gt48 24.52%、meanAbs 57.98，输出 686x2883 vs 参考 2163x8763）、`textpb-segoeui-cell-q3`（IoU 0.1142、gt48 27.91%、meanAbs 66.98，输出 504x2875）→ 文本段落布局/字体回退/双缓冲（playback）与实际字体度量不匹配。
- **分析**：库未加载系统字体，采用估算/矢量字形近似绘制（`drawStringRGBA` 等），不可能匹配真实 GDI 光栅化、ClearType、Hinting 与 Escapement 旋转。**定性为架构性近似差异而非单点 bug**；但 EMF+ 文本记录中的抗锯齿/网格适配模式被忽略是可定位的改进点。修复成本高，建议排在 P0/P1/P2 之后，并先明确目标（与参考像素一致 vs 可读近似）。

#### P2-9 颜色管理 / 光照图表类 `emfrec-ca-*`（待进一步定位）

- `emfrec-ca-illuminant-chart-0..8`：137x137，gt48 94.6%–95.2%、meanAbs 112.4–113.4、IoU 0.4457–0.4458、maxAbs 255、渲染非白 18550 vs 参考缩放 8405。
- `emfrec-ca-control-log-ramp`：527x47，gt48 90.42%、meanAbs 125.02、IoU 0.4533、渲染非白 23599 vs 参考 10966。
- `emfrec-halftone-checker-2x-ca`：IoU 0.9915 但 gt48 43.59%、meanAbs 34.97（半色调/颜色管理）。
- 均无诊断输出（静默近似）。**推测**与 `SETICMMODE`/颜色管理（`records_play_state.go` 中仅保存 `e.dc.icmMode` 未消费）或光照/渐变图表的特定 GDI 记录有关，**原始记录尚未逐条取证，标注为待查**，需在修复阶段前先 dump 确认。

#### P2-10 其它明确的几何/填充错误

- `gpx-texture-clamp.emf`：渲染非白 15116 vs 参考 1300（面积比 11.6，整幅填出纹理），IoU 0.086、gt48 92.05%、meanAbs 87.07 → 纹理画刷 clamp/wrap 模式或边界外区域处理错误（同族 `texture-fill-compressed` IoU 1.0 但 gt48 22.39%，说明纹理本身色偏也存在）。
- `emfrec-gradient-tri.emf`：GDI `EMR_GRADIENTFILL`（7 条），渲染非白 4580 vs 参考 45628（面积比约 0.10），IoU 0.1004、gt48 89.18%、meanAbs 125.67，输出仅 8 种颜色 → 渐变三角形只画出很小一部分/填充不完整。`emfrec-alphablend-sweep.emf`（259 条 `EMR_ALPHABLEND`）IoU 1.0 但 gt48 83.45%、meanAbs 66.77、maxAbs 246 → alpha 混合强度/色偏。
- `sample-clip-gdi.emf`：`SELECTCLIPPATH` 非矩形路径裁剪未实现（诊断），渲染 299x250，IoU 0.8437、gt48 13.78%，参考 900x753。
- `emfrec-palette-dib.emf`：见 P1-3，`REALIZEPALETTE` 未实现，gt48 29.67%、meanAbs 32.25。

### P3 —— 光栅近似 / 边缘与颜色差异（IoU 尚可，但像素差大，多为抗锯齿/采样/颜色空间差异）

| 类别 | IoU 中位 | gt48% 中位 | meanAbs 中位 | 典型证据与判断 |
|---|---:|---:|---:|---|
| rotate | 0.956 | 20.57 | 18.25 | `rotate-rect-25deg` IoU 0.9097、gt48 30.40%；`rotate-roundrect-30deg` IoU 0.966、gt48 18.12% → 斜边抗锯齿/像素中心采样差异 |
| pattern | 0.980 | 61.17 | 48.66 | `pattern-fill-rect-color` IoU 0.9758、gt48 61.17%、meanAbs 48.66；单色/彩色图案画刷的像素排列/颜色与参考不同（非采样误差可解释，疑图案原点/缩放或颜色） |
| texture | 1.000 | 22.39 | 12.77 | `texture-fill-compressed` IoU 1.0、gt48 22.39% → 纹理颜色/解压偏差；另有 `gpx-texture-clamp` 严重错误见 P2-10 |
| image | 0.950 | 16.67 | 12.20 | `image-draw-png` IoU 0.9501、gt48 16.67% |
| skew | 0.959 | 30.85 | 30.42 | `skew-rect` IoU 0.9591、gt48 30.85% |
| rop2 | 0.951 | 13.67 | 15.18 | `rop2-bitwise-grid` IoU 0.9487、gt48 15.41%；`rop2-bitwise-path-bracket` IoU 0.9532、gt48 11.93% |
| rop3 | 0.925 | 66.65 | 75.57 | `rop3-grid-hatch` IoU 0.8529、gt48 74.73%、meanAbs 85.76；`rop3-grid-solid` IoU 0.8542、gt48 75.03%；`rop3-patblt-hatch` IoU 0.9402、gt48 12.03% → ROP3 逻辑运算组合（尤其含图案/阴影画刷的网格）结果颜色大面积不符，疑 ROP3 真值表/背景混合或图案画刷叠加错误；`rop3-stretch-sampling` IoU 0.9645、gt48 30.18% |
| raster | 0.934 | 31.16 | 34.84 | 4 个出图均 major-diff：`raster-ellipses-rotated` IoU 0.9434、gt48 29.17%；`raster-bench-shapes` IoU 0.7709、gt48 84.02%、渲染非白 118550 vs 参考 131688；另 11 个 play-error 多由 cosmetic pen 0 引起（P1-1） |
| pen | 0.381 | 3.18 | 8.81 | 8 个 minor-diff（`pen-id`、`pen-custom-id`、`pen-rotate45`、`pen-translate`、`pen-scale4x1-dash(-aa)`、`pen-skew-horizontal`、`pen-zero-scale4x1`，gt48 0.12%–1.53%）说明基本绘制正确；但 8 个 IoU<0.1：`pen-anchor-{diamond,round,square}anchor(-aa)` 6 个 IoU 0.0（渲染非白 504 vs 参考约 390–423，线帽形状未实现/错位），`pen-scale3-dash(-aa)` IoU 0.0（渲染非白 202 vs 参考 352，虚线段缺失），`pen-scale3`/`-rotate45-translate` 面积比 0.259、IoU 0.248，`pen-scale4x1(-aa)` 面积比 0.31、IoU 0.307 → 几何笔线帽（方/圆/菱）、虚线相位与缩放宽度尚未正确实现 |
| emfrec-halftone-checker-2x-ca | — | — | — | 见 P2-9 |
| gpx-rec-hatch / -origin | — | 54.18 / 54.21 | 49.07 / 49.08 | IoU 0.906/0.908、渲染非白 12720 vs 参考 14036/14008 → 阴影画刷在旋转/原点设置下颜色或密度明显不同（可能阴影位图颜色映射/旋转插值），但非卡死样本，待细查 |
| emfrec-alphablend-sweep | — | 83.45 | 66.77 | 见 P2-10 |

## 5. 最差样本 Top（按 pixGt48% 排序，节选）

| 文件 | 类别 | 输出 vs 参考 | gt48% | meanAbs | IoU | maxAbs | 归因 |
|---|---|---|---:|---:|---:|---:|---|
| gpx-lin-sigma.emf | gpx | 159x99 / 480x300 | 100.00% | 78.58 | 0.9564 | 245 | P2-3 渐变 sigma/颜色插值 |
| grad-path-rect-blend-clamp.emf | grad | 159x99 / 480x300 | 98.95% | 185.86 | 0.117 | 255 | P2-3 路径渐变 |
| grad-path-focus-triangle-50-50.emf | grad | 99x79 / 450x357 | 96.64% | 216.88 | 0.1083 | 255 | P2-3 路径/聚焦渐变 |
| emfrec-ca-illuminant-chart-1.emf（及 7/0/6/3/5/8/4/2） | emfrec | 137x137 / 624x624 | 94.6–95.2% | 112.4–113.4 | 0.4457 | 255 | P2-9 待查 |
| grad-path-focus-ellipse-50-50.emf | grad | 99x79 / 450x357 | 94.34% | 199.44 | 0.1681 | 255 | P2-3 |
| gpx-texture-clamp.emf | gpx | 159x99 / 480x300 | 92.05% | 87.07 | 0.086 | 255 | P2-10 |
| grad-path-ellipse-clamp.emf | grad | 159x99 / 480x300 | 91.81% | 148.13 | 0.0882 | 235 | P2-3 |
| effect-blur-expanded.emf | effect | 63x63 / 285x285 | 90.50% | 120.29 | 0.4659 | 255 | P2-5 |
| grad-path-triangle-clamp.emf | grad | 159x99 / 480x300 | 90.46% | 149.00 | 0.1049 | 225 | P2-3 |
| emfrec-ca-control-log-ramp.emf | emfrec | 527x47 / 2379x219 | 90.42% | 125.02 | 0.4533 | 255 | P2-9 待查 |
| emfrec-gradient-tri.emf | emfrec | 239x199 / 723x603 | 89.18% | 125.67 | 0.1004 | 255 | P2-10 |
| emfrec-alphablend-sweep.emf | emfrec | 255x111 / 771x339 | 83.45% | 66.77 | 1.0 | 246 | P2-10 |
| gpx-rec-tsclip.emf | gpx | 159x99 / 480x300 | 82.67% | 118.08 | 0.0248 | 207 | P2-7 |
| gpx-rec-tsclip-state.emf | gpx | 159x99 / 480x300 | 75.38% | 102.46 | 0.3729 | 223 | P2-6/7 |
| rop3-grid-hatch.emf | rop3 | 224x223 / 675x675 | 74.73% | 85.76 | 0.8529 | — | P3 |

完整数据见 §10.4 各表（原始 `compare_s1.csv` 等 s1~s11 回归产物在后续整理中已不在磁盘上，历史数字保留自当时报告；当前保留的是 s12/s12b/s13 的 CSV 与输出，位于仓库外目录，见 §2.4）。

## 6. 表现最好 / 可作回归基准的样本

- **identical**：`gpx-lin-preset5-huge.emf`（159x99，meanAbs 0.2569、maxAbs 2、IoU 1.0）。
- **minor-diff 24 个**（gt48% < 2%）：
  - compat（6）：`compat-playback-{id,r107,r21,r32x11,r34,r43}-null`，419x299，meanAbs 0.88–1.27，gt48 1.15%–1.63%，IoU 0.8995–0.9222（正视口范围 + BS_NULL 透明画刷，纯抗锯齿差异）；
  - emf（3）：`emf-roundrect-mode-adv-null`、`emf-roundrect-mode-compat-null`（479x299，meanAbs ≈1.44–1.48，gt48 ≈1.72%–1.77%，IoU ≈0.946–0.947）、`sample-gradient-clip`（319x299，gt48 0.38%，IoU 0.9741）；
  - gpx（2）：`gpx-clipregion`（gt48 0.64%、IoU 0.9638）、`gpx-rec-multiformat-ignored`（gt48 0.98%、IoU 0.9783）；
  - pen（8）：`pen-custom-id`、`pen-id`、`pen-rotate45`、`pen-translate`、`pen-scale4x1-dash(-aa)`、`pen-skew-horizontal`、`pen-zero-scale4x1`（meanAbs 1.17–2.60，gt48 0.12%–1.53%）；
  - text（5）：`text-escapement-playback__text-escpb-{arial,couriernew,segoeui,tahoma,timesnewroman}-12`（meanAbs 2.52–3.10，gt48 1.26%–1.47%，但 IoU 仅 0.0007–0.0012，属“笔画少所以 gt48 低”，不能当作正确）。
- **both-blank**：`codec-jpeg-12bit-playback.emf`（279x179，参考非白 0）。
- **出图全白 45 个**：compat 24（P2-2）、grad 12（P2-4 type 1）、gpx 6（`gpx-fillpath-winding`、`gpx-pen-inset-multiwind-aa`、`gpx-pen-inset-multiwind-aliased` 为 type 3；`gpx-metafile-scaled`、`gpx-rec-fillregion(-aa)` 无诊断待查）、codec 2（type 5）、both-blank 1。

## 7. 已排除或需注意的干扰因素

1. **参考图重采样**：所有参考与库输出尺寸不同（比例中位约 3x），LANCZOS 缩放导致细线/文字/渐变边缘的 gt16/gt48 天然偏高；因此像 rotate、rop2、image、skew 这类 IoU>0.94 且差异集中在边缘的，暂列为 P3 近似差异，不应直接当 bug 修。
2. **参考非 GDI 实拍**：参考 PNG 由第三方渲染器产出，个别颜色（如 textx-opaque-aa 参考中心 (255,250,183) 而渲染黑）可能涉及参考渲染器的调色板/字体行为差异；修复前需用 Windows GDI（或至少对照记录语义）确认哪一侧正确。
3. **字体差异**：text/textx/textpb 的失配主要是库近似字形 vs 真实字体光栅化，属架构性预期差异；只有 EMF+ 文本抗锯齿/网格适配模式被忽略可视为可修缺陷。
4. **wmf-embedded-emf.recovered.emf**：WMF 嵌入 EMF 的恢复样本，基线回放报 cosmetic pen width 错误，不属 MS-EMF 范围，可从统计口径剔除。修复 P1-1 后 s3 起不再报该错并出图，但仍仅随批记录、不据此宣称 MS-EMF 符合性；其指标 s9 起出现回落，见 §11.2。
5. **未覆盖路径**：本次只测 `NewRasterDevice + Parse + Play + dev.Image()` 的 1x 路径，未测 `RenderToImage`（2x 超采样）与 `Decode` 路径的指标；仅对 24 个全白 compat 抽查过三路径均全白。未做 3x 渲染对照。
6. **原始记录未取证的条目**：区域记录 Bounds（P2-1）、`emfrec-ca-*`（P2-9）、`gpx-metafile-scaled`/`gpx-rec-fillregion*` 空白、`gpx-rec-hatch*` 颜色差异、`gpx-rec-container-page` 等，修复前需先用 `dump2.py`/`dump_plus1.py` 补取证。修复阶段已对其中一部分补取证并处理：区域 Bounds→s8（§9、§10）；hatch/mono/ExtFloodFill/区域显式画刷→s9；ROP3/PatBlt/Stretch/SETDIB 扫描线→s10。`emfrec-ca-*`、`gpx-metafile-scaled`/`gpx-rec-fillregion*`、`gpx-rec-hatch*` 的颜色/密度差异等仍未闭环，见 §11。

## 8. 结论与建议修复路线（s1 基线结论）

1. **结论**：855 个文件中仅 1 个达到“最大通道差≤16”的近似一致（且为简单渐变预设），24 个 minor-diff，597 个 major-diff；188 个文件根本未能回放（其中 186 个由 2 类严格校验误拒 + 1 类调色板误拒造成，1 个卡死）。失败主因集中在**严格校验过严**与**EMF+ 若干核心对象/状态未实现或错误**，真正的崩溃级缺陷是 `plusState.clone/plusRestore` 的 Save/Restore 簿记。
2. **修复优先级建议**：
   - **P0**：Save/Restore 卡死（改 `plusRestore` 索引语义 + `clone()` 不再递归拷贝 saves/containers），加回归测试；
   - **P1**：放宽 cosmetic pen width 校验（~141 文件）、EXTCREATEPEN 空 DIB offset/size 校验（40 文件）、ColorRef Reserved 调色板位（1 文件）——投入小、恢复回放覆盖面最大，改完后需重跑全量看新暴露的渲染差异；
   - **P2 第一梯队**：EMF+ 渐变（线性 gamma/sigma/翻转 + 路径渐变颜色与裁剪）与 EMF+ 对象 type 1/2/3/5 解码；这些是 major-diff 中最集中的可定位错误；
   - **P2 第二梯队**：负视口范围镜像（72 个 compat）、EMF+ 相对坐标/容器/裁剪（`gpx-rec-relative`/`container`/`tsclip*`）、TS Graphics 压缩记录、Effect 实现与扩边尺寸、半透明合成；
   - **P2 第三梯队**：颜色管理/光照图表（先取证）、EMF_GRADIENTFILL、纹理 clamp、ROP3 图案组合、线帽/虚线几何；
   - **P3**：文本字体（架构性，需先定目标）、旋转/抗锯齿边缘近似（接受或另行增强超采样）。
3. **下一步（已执行）**：基线报告完成后，后续已按上述优先级分阶段修改库源码、补单元测试并每轮全量回归（s2→s13），详见 §9 修复总览、§10 回归对比与 §11 残留项/取舍。上述 P0/P1 与部分 P2、P3 已完成（含 s12~s13 的路径录制、`SELECTCLIPPATH` 路径裁剪、`WIDENPATH` 非零环绕与 `sample-clip-gdi` 近似一致）；EMF+ 渐变/对象/Effect、负视口镜像、调色板设备映射、矢量后端裁剪与文本字体等仍未完成，不应把本报告理解为全部缺陷已解决。基线数字保留在 §1~§8 仅供对照，当前状态以 §10 的 s13 结果为准（s1~s11 历史数值取自当时报告，s12 起可由保留的 CSV 复核）。

---

## 9. 修复总览（按阶段）

基线（s1）之后的修改按报告优先级分轮进行（s2→s13）。每轮都：改生产代码 → 在既有测试文件中补定向单测 → `go test ./...` → 用 §2.4 的批量器对 855 个文件全量重渲染并生成 `sN` 输出与 CSV → 与上一轮对比状态、指标与 PNG 哈希。下表“轮次”是回归产物编号，不是提交号（本轮工作统一提交一次）。

| 轮次 | 对应缺陷 | 根因与修改要点 | 主要测试证据（文件内真实 `Test*`） |
|---|---|---|---|
| s2 | P0 Save/Restore 卡死/指数膨胀 | `emfplus_play.go` 的 Save/Restore 原实现把 Restore 载荷当 1 基栈位置，越界静默忽略；`plusState.clone()` 又递归深拷贝 `saves`/`containers`，每次 Save 复制的数据随深度指数增长（`gpx-rec-hatch-rotated` 因此超时）；Restore 仅在 `p.containers==nil` 时才放回容器栈，也会与快照不一致。改为：Save 记录生成器赋予的 level（载荷 `StackIndex`）与当前状态快照，缺失载荷用栈位置，栈深上限 `plusSaveDepthLimit=1024`，超限写诊断并返回；Restore 从栈顶向下匹配同 level 的最新保存项，连同其上各项一起弹出，未命中弹最近状态；恢复后总是放回恢复前的活跃对象表/对象计数/容器栈/剩余保存栈；`plusState.clone()` 只复制绘制状态与裁剪（`clip.clone()`），不复用递归栈拷贝（emfplus_play.go、emfplus_types.go，新增 `plusSaveEntry{level, state}`）。注：P0 修复只解决卡死与状态簿记，不改变 EMF+ 画刷本身的绘制精度 | `emfplus_play_test.go`：`TestPlusSaveRestoreStackBounded`（新增）；既有 `TestPlayPlusSaveRestoreAndContainers` 等保持通过 |
| s3 | P1-1 cosmetic 宽误拒；P1-2 空 DIB 误拒 | `records_play_objects.go` 的 CREATEPEN/CREATEBRUSHINDIRECT 移除 `cosmetic pen width must be 1` 拒绝，只保留线型/几何/Reserved 校验；legacy `playCreatePen` 以 `int32(rawWidth)` 保留宽度（下限 1）；`playExtCreatePen` 对非几何/cosmetic 宽度统一归一为 1，几何笔保留原值。`emf.go recordDataRange` 允许空 DIB：`offset=size=0`，或 `size=0` 且 `offset==len(rec)`（Windows 的常见编码）；其余一零一非零、越界/未对齐仍拒绝（emf.go、records_play.go、records_play_objects.go） | `extcreatepen_test.go`：新增 `TestPlayExtCreatePenCosmeticWidthNormalized`（legacy/cosmetic 宽 0、cosmetic dot 宽 2、用户线型、legacy PS_ALTERNATE 宽 2 均严格成功、`p.width==1`、零诊断）、`TestExtCreatePenDIBFixture`、`TestPlayExtCreatePenDIBRanges` 等 15 个 |
| s4 | P1-3 ColorRef/调色板 | `dc.go` 新增 `validColorRefReserved`（接受 0x00 RGB、0x01 PALETTEINDEX、0x02 PALETTERGB，0x10 部分生成器直色按直色处理）、`resolveColor`（0x01 查当前 DC 调色板，缺省用 `stockDefaultPalette`：256 项底色黑 + Windows 20 个静态色；越界回退不透明纯黑）；CREATEPEN/CREATEBRUSHINDIRECT、SETPIXELV、SETBKCOLOR/SETTEXTCOLOR 统一校验；笔/刷/文字/像素/填充消费点改用 `resolveColor`；调色板条目按 wire 的 R,G,B,Flags 读入；DC 默认背景白、文字黑（records_play_objects.go、records_play_geom.go、records_play_state.go、device_render.go、raster.go、records_play.go、dc.go） | `palette_records_test.go` 扩充；`hatch_test.go` 的 `TestDefaultDCBackgroundAndTextColors` 等 |
| s5 | POLYDRAW16 尾部不完整贝塞尔 | `records_play.go playPolyDraw`：GDI 生成的路径可能以仅两个连续 BEZIERTO 点结尾（缺第三点），回放丢弃该不完整曲线而不是整条记录报错；其余 BEZIERTO 点数不足仍严格报错 | `records_play2_test.go` / `geom_path_records_test.go` 相关 `TestPlayPolyDraw` 系列（既有） |
| s6 | 宽笔 Raster 描边、DC 默认色、INSIDEFRAME 第一版 | Raster 按真实笔宽描边（含超采样放大、克隆/变换下的宽度）；补齐 DC 默认状态与调色板解析联动；`insideframe.go` 首次加入 PS_INSIDEFRAME 内描边语义（几何椭圆/圆角矩形/弧/弦/扇形），但首版几何过冲（见 s7） | `extcreatepen_test.go`、`extcreatepen_render_test.go`（含既有契约 `TestExtCreatePenRenderPatternAndHatchStaySolid` 未改）、`raster_test.go`、`hatch_test.go` 的 `TestRasterHatchInsideFramePen` |
| s7 | INSIDEFRAME 几何修正 | 首版把笔环画得过大（s6 部分样本非白像素反增）。改为“先内缩 hw 得到 G，再以半径 hw 的圆头胶囊沿 G 描边”，使外轮廓贴原边界、可见笔环厚度等于笔宽、填充每侧内缩一个笔宽（insideframe.go） | `hatch_test.go`：`TestRasterHatchInsideFramePen` 等 |
| s8 | P2-1 区域记录 Bounds 误拒 | `region_ops.go decodeRegionOp` 不再要求 `Bounds` 严格包围 `RegionData`：GDI 按设备空间区域包围盒写 Bounds（右/下常为 inclusive，可能比逻辑 RegionData 小 1）；现仅在 RegionData 非空时要求 Bounds 正面积，回放按 live DC 的 RegionData 几何绘制、不裁源几何；RgnDataSize/Size/几何解析仍严格（region_ops.go） | `region_ops_bounds_test.go`（新增/更新）：`TestRegionBoundsRejectsDegenerateEnclosure`、`TestRegionBoundsPriorityAndWireRecovery`、`TestRegionBoundsValidAndEmptyRaster` |
| s9 | hatch/mono/ExtFloodFill/区域显式画刷（及 PAT 风格化消费） | `hatch.go`：BS_HATCHED 且 Hatch 0..5（HS_HORIZONTAL..HS_DIAGCROSS）按 8×8 掩码逐像素采样（前景/背景/BK_TRANSPARENT/ROP2/brush origin）；`decodeMonoPattern`/`monoPattern` 解码 EMR_CREATEMONOBRUSH 的 1bpp 位图（set 位=背景色，clear 位=文字色/透明跳过）；DIB 图案保留 alpha 并逐像素平铺；`playExtFloodFill` 修正 wire 字段偏移（Start PointL@8、Color@16、Mode@20）并校验 FloodFillMode；`raster.go floodFill` 改用 `resolveColor`/画刷采样/ROP2；区域显式画刷（region_ops_raster.go `regionBrushSampleAt`/`regionBrushHasInk`）与 insideframe 也消费上述采样（records_play.go、hatch.go、types.go、raster.go、region_ops_raster.go、region_ops.go、insideframe.go） | 新增 `hatch_test.go`（12 个，含 `TestHatchMasksAndOrigins`、`TestDecodeMonoPattern`、`TestRasterHatchRectangleOpaqueTransparentAndROP`、`TestRasterMonoBrushRectangleAndPolygon`、`TestRegionExplicitBrushesHatchMonoAndOrigin` 等）；`floodfill_test.go` 扩充到 13 个（含 `TestExtFloodFillWireFieldOrder`、`TestFloodFillMatchesReferenceBFS`、`TestFloodFillPatternTilingAndAlpha` 等）；`region_ops_test.go`（10 个）、`region_ops_wire_test.go` |
| s10 | ROP3/PatBlt/StretchBlt/StretchDIBits/SETDIB 扫描线 | 新增 `rop3.go`（256 项 ROP3 真值表 `rop3Byte/rop3RGB/rop3NeedsP/rop3NeedsS`）、`rop3_raster.go`：Raster 的 `patBltROP3`（P=画刷不透明采样、S=白、D=目标）、`stretchROP`（S=源快照双线性采样强制不透明、P=画刷、逐像素真值表不透明写回并遵循裁剪；支持 BITBLT/STRETCHBLT/STRETCHDIBITS 的非拷贝 ROP）、`drawDIBScanlines`（逐扫描线写像素、超采样 cell×cell、原样 RGBA 不混合）；新增 `dib_scanlines.go`：`playSetDIBitsToDevice`/`decodeSetDIBRows` 解码 1~32bpp、BI_RGB/BI_BITFIELDS、12~124 字节头、top-down、clrUsed 调色板、GM_COMPATIBLE 行映射与 xSrc 裁剪；`playBitmapRecord`/`playBitBlt`/`playStretchDIBits`/`playPatBlt`/`playPatBltFromRecord` 按记录分派，旧/矢量后端保持原有近似（device_render.go、records_play.go、dib.go、raster.go） | 新增 `rop3_test.go`（20 个，含 `TestRop3ByteTable`、`TestRop3NamedOperations`、`TestRop3PatBltSolidExhaustive`、`TestRop3StretchROPDevice`、`TestRop3StretchDIBitsWire`、`TestRop3LegacyDeviceFallback`、`TestRop3RenderBackendDispatch` 等）；新增 `setdib_test.go`（17 个，含 `TestSetDIBDecodeScanlinePlacement`、`TestSetDIBPaletteClampAndTruncation`、`TestSetDIBPaletteCoreHeader`、`TestSetDIBBitfields*`、`TestSetDIBPlaybackDispatch`、`TestSetDIBRasterDeviceScanlines`、`TestClipRasterDIRECTWireSetsDIBitsToDevice` 等，内置独立解码 oracle） |
| s11 | 契约测试补齐与复核 | 复核各轮改动的契约边界与既有测试断言（对象表 wire、区域、DIB、状态记录快照等），补齐/校正测试；无新增生产行为改动 | 见 §10.7 `go test -count=1 ./...` 与 `go vet ./...` |
| s12 / s12b / s13 | `BEGINPATH…ENDPATH` 录制期绘制、`SELECTCLIPPATH` 真路径裁剪、`ROUNDRECT`/弧族入路径、`WIDENPATH` | 三轮是同一批工作区改动（尚未单独提交，按全量回归产物编号区分）。`records_play_geom.go`：`RECTANGLE`/`ELLIPSE`/`ROUNDRECT` 及 `ARC`/`CHORD`/`PIE` 在 `inPath` 时改为 `appendFigure` 写入 pending path 而不立即绘制（`SETPIXELV` 例外仍立即绘制）；`BEGINPATH` 重置路径，`ABORTPATH` 丢弃并清 `widened`，`FILLPATH/STROKEPATH/STROKEANDFILLPATH` 消费后 reset 并退出 `inPath`。`records_play.go`：`selectClipPath` 取代原先的 `clipUnsupported`； `polygons()` 经 `toDevice` 固化为设备空间 `clipPathRegion`（记录当时 `evenOdd = polyFillMode!=WINDING && !widened`），以 `gdiClipPath` 节点经 `combineClipNode` 与旧矩形/表达式按 AND/OR/XOR/DIFF/COPY 组合；无界默认裁剪下 OR/XOR/DIFF 走 `clipUnsupported`；空路径 no-op；不消费路径。新增 `clip_expr.go`：`gdiClipOp`、`clipNode`（rects/path/and/or/xor/diff）、`effectiveClipNode`、`pathClipRegion`、像素中心单采样 `rasterizeClipPath`/`clipMask`、`exprAllows`/`exprBounds`、`offsetClipNode`。`path.go`：`widened` 标记、`clearWidened`、`curveTo`、`appendFigure`、`polygons` 支持曲线展平；`playWidenPath` 写 `widened=true` 并换用 `lineSegments` 逐段生成四边形；`fillPath` 对 widened 按非零环绕。`dc.go`/`raster.go`/`records_play.go`：`clipExpr` 字段、`clone`/`SAVEDC`/`RESTOREDC` 恢复表达式、`INTERSECTCLIPRECT/EXCLUDECLIPRECT/OFFSETCLIPRGN/EXTSELECTCLIPRGN/SETMETARGN` 在表达式下的组合或 no-op、`inClip`/`clipBounds`/`inClipBounds` 接入全部 Raster 绘制入口。`device_render.go`：`fillPath` 对 widened 路径强制非零环绕。**s12 首版使 5~6 个样本指标回退**（见 s12b）。同轮修复首版两个实现缺陷：`clipMask.at` 位索引错误与 `clipExprRects` 缓存未随变换失效 | 新增 `clip_path_mask_test.go` 4 项、`clip_path_widen_test.go` 6 项、`clip_path_expr_test.go` 9 项 |
| s12b | s12 首版回退修正 | 修正 s12 首版导致的路径录制/加宽与裁剪组合回退：`emfrec-path-abort`、`emfrec-path-widen-outline`、`raster-paths`、`sample-clip-gdi` 的像素指标恢复到 s11 记录值；`emfrec-path-flatten` 停在 33.9525（s11 为 33.8075，s12 首版即为此值）；`emfrec-path-widen` 反而由 s11/s12 的 65.4326 改善到 42.5986。状态计数与诊断构成与 s12 相同 | 定向测试同上 |
| s13 | （同一工作区的最终代码状态）全量回归 | 相对 s12b 的实测差异：`emfrec-path-flatten` 33.9525→21.2836（IoU 0.7943→0.8984）、`emfrec-path-widen` 42.5986→32.359（IoU 0.8398→0.9172）、`sample-clip-gdi` 22.8709→0.3214（IoU 0.8476→0.9901，gt48 10000→2，major-diff→near）、`emfrec-path-abort` 仅诊断 1→0（像素不变）；`emfrec-path-widen-outline`（20.2253）与 `raster-paths`（14.9378）保持 s12b 的数值（即 s11 记录值）。合计 4 行变化，其余 851 行除 `renderMs` 外所有指标列不变 | 新增 `clip_path_stream_test.go` 5 项、`clip_path_renderer_test.go` 3 项；§10.7 全量实测 |

各轮回归产物对应关系：三轮全量产物（CSV/JSON/PNG）分别保存为 s12、s12b、s13，对应同一批未提交改动在不同修订时刻的快照；中间快照未单独提交，因此本表只按可复核的产物差异描述。s13 之后工作区未再改生产代码，仅整理文档与台账；s13 产物可用当前代码按 §2.4 命令复现，s12/s12b 为历史快照，不能用最终代码重新生成相同数值。

说明：`docs/protocol-coverage.json` 仅同步记录本轮涉及条目的实现/测试位置与说明。台账已同步 `EMR_SELECTCLIPPATH`（记录 67，`structureStatus` 更新为“结构完成”，语义/测试仍“未审计”）与 `EMR_WIDENPATH`/`EMR_FLATTENPATH`（记录 65/66，三状态保持原值）的 `implementationFiles`/`testFiles`/`testNames`/`notes`，登记 `clip_expr.go` 与 5 个新测试文件；其余条目的结构/语义/测试三状态保持原值（未宣称完成规范审计）。既有契约 `TestExtCreatePenRenderPatternAndHatchStaySolid`、SVG/RenderBackend 回调相关断言未被削弱；矢量后端忽略 EMF 裁剪的状态由新测试显式固化，而非悄悄放宽。

## 10. 回归结果对比

### 10.1 逐轮状态分布（855 个文件）

两轮 CSV 族口径见 §2.4：s1~s6 取 `compare_sN.csv`，s5~s13 取 `compare2_sN.csv`（等比对齐）。s6 两族状态计数相同但个别 pen 样本归类不同，见 §11.4。s12/s12b/s13 为当前保留在磁盘、可逐行复核的三轮（均为 `compare2.py` 口径，s13 新增 `near` 列）。

| 轮次 | 口径 | major-diff | render-blank | minor-diff | parse-error | play-error | both-blank | identical | near | 输出 PNG 数 |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| s1 基线 | compare | 597 | 44 | 24 | 45 | 143 | 1 | 1 | — | 667 |
| s2 | compare | 597 | 44 | 25 | 45 | 142 | 1 | 1 | — | 668 |
| s3 | compare | 761 | 58 | 27 | 5 | 2 | 1 | 1 | — | 848 |
| s4 | compare | 762 | 58 | 27 | 5 | 1 | 1 | 1 | — | 849 |
| s5 | compare | 763 | 58 | 27 | 5 | 0 | 1 | 1 | — | 850 |
| s6 | compare | 762 | 58 | 28 | 5 | 0 | 1 | 1 | — | 850 |
| s5 | compare2 | 763 | 58 | 27 | 5 | 0 | 1 | 1 | — | 850 |
| s6 | compare2 | 762 | 58 | 28 | 5 | 0 | 1 | 1 | — | 850 |
| s7 | compare2 | 762 | 58 | 28 | 5 | 0 | 1 | 1 | — | 850 |
| s8 | compare2 | 767 | 58 | 28 | 0 | 0 | 1 | 1 | — | 855 |
| s9 | compare2 | 767 | 58 | 28 | 0 | 0 | 1 | 1 | — | 855 |
| s10 | compare2 | 767 | 58 | 28 | 0 | 0 | 1 | 1 | — | 855 |
| s11 | compare2 | 767 | 58 | 28 | 0 | 0 | 1 | 1 | — | 855 |
| s12 | compare2（首版路径裁剪） | 767 | 58 | 28 | 0 | 0 | 1 | 1 | 0 | 855 |
| s12b | compare2（回退修正） | 767 | 58 | 28 | 0 | 0 | 1 | 1 | 0 | 855 |
| s13 | compare2（最终工作区） | 766 | 58 | 28 | 0 | 0 | 1 | 1 | 1 | 855 |

- s1~s11 的 `near` 列以 `—` 表示当时口径没有该档（历史 CSV 已不在磁盘，不能复核当时脚本是否含该分支）；s12/s12b 的保留 CSV 中 `near` 计数为 0，状态集合与 s11 完全相同；s13 的 766+58+28+1+1+1+0+0 = 855，首次出现 `near` 1（`sample-clip-gdi`，由 s12b 的 major-diff 迁移而来）。
- s12/s12b/s13 三行均来自 `D:\emf\_batch_out\compare2_s12.csv`、`compare2_s12b.csv` 与 `D:\emf\_batch_harness\compare2_s13.csv` 逐行统计；三轮 `parseErr/playErr/panic` 均为 0，`outW/outH` 非空 855 行，输出 PNG 各 855 张。

- **错误全部归零**：s1 的 188 个未出图文件（45 parse-error + 143 play-error）到 s8 全部进入渲染阶段并产出 PNG（s8 起输出 855 张）；s8~s13 无 parse-error、无 play-error、无 panic、无超时（s12/s12b/s13 三份 CSV 的 `parseErr/playErr/panic` 列逐行为空，JSON 中亦无错误条目）。
- 卡死的直接原因（P0）在 s2 解决：`gpx-rec-hatch-rotated` 从 `TIMEOUT: exceeded 12s` 变为约零点几秒出图（s11 全量渲染合计 11420 ms，单文件最大 455 ms `effect-blur-expanded`；s10 合计 11951 ms、最大 478 ms；s1 合计 17574 ms 中仅该超时样本就占 12000 ms）。注意其出图结果仍是 major-diff（见 §10.4），P0 修复只解决卡死/膨胀与 Save/Restore 状态簿记，不等于阴影图案已正确。s12/s12b/s13 的批次耗时见下。
- s12/s12b/s13 耗时（保留日志与 CSV 实测）：批次总耗时 s12 26.042s、s12b 24.943s、s13 25.727s（各 855 个文件）；CSV `renderMs` 合计 s12 12242 ms（最大 494 ms `effect-blur-expanded`）、s12b 11794 ms（最大 475 ms 同文件）、s13 12283 ms（最大 474 ms 同文件；其后 `texture-fill-compressed` 194 ms、`gpx-texture-flipy` 100 ms、`pen-axis-scale-3x2-w4` 99 ms、`pen-axis-scale-4x1-w4` 95 ms）。批次耗时含进程启动、解析、写 855 张 PNG 与 JSON，与 CSV 的纯渲染毫秒合计不是同一口径；三轮均无新增超时或性能退化迹象。
- 状态计数看似“major-diff 增加、minor-diff 略增”：实质是原先无法回放的 188 个文件恢复出图后被重新分类（多数为 major-diff，少数 render-blank/minor-diff），并非原可出图样本大面积退化；原可出图样本中唯一状态变化见 §10.3。s12/s12b→s13 仅 `sample-clip-gdi` 由 major-diff 迁为 near。
- 需要强调：**状态码只反映前景与 gt48% 阈值**。s8→s11 状态计数完全不变，但 s9、s10 均实际改变了一批文件的像素与指标（既有大幅改善也有回落）；s12/s12b/s13 状态计数几乎不变，但 s12b→s13 有 4 个文件指标实际变化（§10.3、§10.4），详见 §10.3~§10.5。

### 10.2 错误与诊断归零过程

| 轮次 | parse-error 明细 | play-error 明细 |
|---|---|---|
| s1 | 45 = `DIB header offset and size must both be zero or nonzero` 40 + `region record Bounds do not enclose the non-empty RegionData` 5（`emfrec-fillrgn-scaled` offset 10896 #341 type 71、`emfrec-fillrgn` 14052 #438 type 71、`emfrec-framergn` 14064 #439 type 72、`emfrec-invertrgn` 9708 #302 type 73、`emfrec-paintrgn` 14064 #439 type 74） | 143 = `cosmetic pen width must be 1` 141 + `brush ColorRef.Reserved must be 0x00 ...`（`emfrec-palette-index` offset 11960 #373 type 39）1 + `TIMEOUT: exceeded 12s`（`gpx-rec-hatch-rotated`）1 |
| s2 | 同 s1（5 个 region） | 142 = cosmetic 141 + brush 1（超时样本已出图，转为 major-diff） |
| s3 | 5（region，待 s8） | 2 = brush 1（待 s4）+ `POLYDRAW BEZIERTO must contain three consecutive points` 1（`emfrec-polydraw16` offset 11300 #358 type 92，待 s5） |
| s4 | 5 | 1 = POLYDRAW（待 s5） |
| s5~s7 | 5（region，待 s8） | 0 |
| s8~s11 | 0 | 0 |

s11 的 `Diagnostics()` 与 s10 完全相同：**1266 条 / 177 个文件**，全部为 8 类提示性诊断，无残缺消息、无 `error` 字段。s1 为 1261 条/172 文件；新增的 5 条来自 5 个原先在解析/回放阶段就失败、现可进入渲染的文件：`emfrec-palette-index`（+1 `REALIZEPALETTE`，s4 起）、`emfrec-path-abort`/`-flatten`/`-widen`（各 +1 `SELECTCLIPPATH`，s3 起）与 `emfrec-fillrgn-scaled`（+1 Raster 区域缩放，s8 起）；其余诊断集合逐文件不变。逐轮条数/文件数：s1、s2 为 1261/172；s3 1264/175；s4~s7 1265/176；s8~s11 1266/177。**s12/s12b 逐条读取 `results_s12.json`/`results_s12b.json` 的 `diags` 与 s11 完全相同（1266 条/177 文件/8 类）；s13 为 1262 条/173 文件/7 类**：`SELECTCLIPPATH requires non-rectangular path region geometry; not implemented` 的 4 条全部消失（`emfrec-path-abort`、`emfrec-path-flatten`、`emfrec-path-widen`、`sample-clip-gdi` 均零诊断），其余 7 类条数与文件数不变（`EmfPlusDrawImagePoints…` 1210、type 3 为 20、type 2 为 14、type 1 为 12、type 5 为 3、`REALIZEPALETTE` 2、Raster 区域 1）。带诊断文件 177→173（减少的 4 个即上述 emfrec×3 与 emf×1）。其余 682 个文件零诊断（大量差异仍是静默近似）。**下表条数与文件数为 s13 实测**：

| 诊断消息 | 条数 | 文件数 | 代表文件 |
|---|---:|---:|---|
| `EmfPlusDrawImagePoints effect flag set without serialized effect` | 1210 | 149 | effect 2 个（654 条）+ 147 个 plus 样本 |
| `unable to decode EMF+ object type 3`（Path） | 20 | 4 | `gpx-clippath-winding`、`gpx-fillpath-winding`、`gpx-pen-inset-multiwind-aa`、`gpx-pen-inset-multiwind-aliased` |
| `unable to decode EMF+ object type 2`（Pen/自定义线帽） | 14 | 2 | `gpx-rec-customcap`、`gpx-rec-customcap-aa` |
| `unable to decode EMF+ object type 1`（PathGradient） | 12 | 12 | `grad-path-focus-{0-50,100-25,25-100,50-0}`（及 `-ellipse-`、`-triangle-` 变体） |
| `unable to decode EMF+ object type 5`（Image/JPEG） | 3 | 3 | `codec-jpeg-12bit-playback`、`codec-jpeg-arith-prog-420-dri2-playback`、`codec-jpeg-arithmetic-playback` |
| `REALIZEPALETTE device palette mapping is not implemented` | 2 | 2 | `emfrec-palette-dib`、`emfrec-palette-index` |
| `Raster region playback requires an axis-aligned positive integer scale and integer translation` | 1 | 1 | `emfrec-fillrgn-scaled` |
| **合计（s13）** | **1262** | **173** | — |

注：s1 已有 `REALIZEPALETTE` 1 条（`emfrec-palette-dib`）与 `SELECTCLIPPATH` 1 条（`sample-clip-gdi`）；s8~s12b 的 `REALIZEPALETTE` 为 2 条、`SELECTCLIPPATH` 为 4 条（其中 3 条是 s3 起新进入渲染的 `emfrec-path-abort`/`-flatten`/`-widen`）；s13 起 `SELECTCLIPPATH` 已归零，`REALIZEPALETTE` 仍为 2 条。s12/s12b 相对 s11 的诊断集合逐条不变（`results_s12.json`/`results_s12b.json` 中仍是 8 种消息、1266 条、177 个文件）；s12b→s13 仅减少 4 条 `SELECTCLIPPATH`。

s13 有诊断的 173 个文件状态分布：plus×major-diff 147、grad×render-blank 12、gpx×render-blank 3、gpx×major-diff 3、emfrec×major-diff 3、codec×render-blank 2、effect×major-diff 2、codec×both-blank 1（合计 173）。按消息来源看，`EmfPlusDrawImagePoints effect flag…` 的 149 个文件 = effect 2 + plus 147；`unable to decode EMF+ object type 3` 4 个、type 2 2 个、type 5 3 个（其中 2 个 render-blank、1 个 both-blank）、type 1 12 个（全部 render-blank）；带诊断的 emfrec 3 个为 `emfrec-palette-dib`、`emfrec-palette-index`（`REALIZEPALETTE`）与 `emfrec-fillrgn-scaled`（Raster 区域缩放）。s12b 时另有 `emfrec-path-abort`/`-flatten`/`-widen` 与 `sample-clip-gdi` 带 `SELECTCLIPPATH` 诊断，s13 已全部清零。38 个 compat render-blank 与 grad 的 40 个 major-diff 出图样本等均无诊断。

### 10.3 逐轮真实像素变化（PNG MD5）与状态迁移

对每轮输出 PNG 求 MD5，区分“新增出图”与“已有文件像素实际变化”，避免只看状态码漏掉指标变化：

| 轮次对比 | 共有 PNG | 像素实际变化 | 新增 PNG | 说明 |
|---|---:|---:|---:|---|
| s1→s2 | 667 | 1 | 1 | 变化 `gpx-rec-save-restore.emf`；新增 `gpx-rec-hatch-rotated.emf` |
| s2→s3 | 668 | 0 | 180 | P1-1/P1-2 恢复的 180 个文件 = 140 个 cosmetic 宽报错样本 + 40 个空 DIB 报错样本；原有出图文件像素不变 |
| s3→s4 | 848 | 0 | 1 | 新增 `emfrec-palette-index.emf`（P1-3） |
| s4→s5 | 849 | 0 | 1 | 新增 `emfrec-polydraw16.emf`（POLYDRAW16） |
| s5→s6 | 850 | 68 | 0 | 宽笔/INSIDEFRAME 第一版/默认色等；见下 |
| s6→s7 | 850 | 6 | 0 | 仅 `emf-insideframe-{arc,chord,ellipse,pie,roundrect,scaled}` |
| s7→s8 | 850 | 0 | 5 | 仅新增 5 个 rgn 样本（`fillrgn-scaled`/`fillrgn`/`framergn`/`invertrgn`/`paintrgn`） |
| s8→s9 | 855 | 14 | 0 | 见下（含回落） |
| s9→s10 | 855 | 14 | 0 | 见下（ROP3/SETDIB 为主） |
| s10→s11 | 855 | 0 | 0 | 除 `renderMs` 波动外，855 个指标与 PNG 哈希全部不变 |
| s11→s12 | 855 | 5（按 CSV 指标列对比 s11 记录值） | 0 | 首版路径裁剪/录制批次。注意：s11 当时的 CSV/PNG 已不在磁盘上，此处只能把 s12 的 CSV 指标列（除 `renderMs`）与 §10 中记录的 s11 数值对照，并非对 PNG 重算 MD5。相对 s11 记录值，首版使 5 行变差：`emfrec-path-abort` 15.7433→44.8887、`emfrec-path-flatten` 33.8075→33.9525、`emfrec-path-widen-outline` 20.2253→49.3776、`raster-paths` 14.9378→23.808、`sample-clip-gdi` 22.8709→23.8909；`emfrec-path-widen` 保持 s11 的 65.4326（尚未体现 s12b 的改善）。其余 849 行与 s11 记录值一致；状态计数与 s11 相同 |
| s12→s12b | 855 | 6（按 CSV 指标列） | 0 | 修正 s12 首版回退：`emfrec-path-abort`、`emfrec-path-widen-outline`、`raster-paths`、`sample-clip-gdi` 恢复到 s11 记录值；`emfrec-path-flatten` 小幅变化后停在 33.9525；`emfrec-path-widen` 由 65.4326 改善到 42.5986。详见下表与 §10.4；`renderMs` 波动不计 |
| s12b→s13 | 855 | 4（按 CSV 指标列） | 0 | `emfrec-path-abort`（仅 `diagCount` 1→0，所有像素指标不变）、`emfrec-path-flatten`、`emfrec-path-widen`、`sample-clip-gdi`；其余 851 行除 `renderMs` 外所有列逐项相同。全部为改善，无回退、无新增出图 |

- s5→s6 的 68 个变化文件：`compat-playback-*` 宽笔样本 24 个（`id/r107/r21/r32x11/r34/r43` 的 `-wide3/-wide7` 12 个，以及 `{mx,mxy,my}-{id,r107,r32x11,r34}-wide3` 12 个）；`compat-widemirror-*` 26 个（`dot-p3-m/u,p4-m/u` 4、`ellipse-p3-u,p4-u` 2、`hline-p3-m/u,p4-m/u` 4、`vline-p3-m/u,p4-m/u` 4、`line-p3-m/u,p4-m/u` 4、`poly3-p3-m/u,p4-m/u` 4、`poly4-p3-m/u,p4-m/u` 4）；`emf-insideframe-{arc,chord,ellipse,pie,polygon,rect,roundrect,scaled}` 8 个；`emf-roundrect-mode-{adv,compat}-wide` 2 个；`emfrec-{anglearc,palette-index,path-widen,polydraw16,polypolyline16}` 5 个；`raster-wide-extra`、`raster-wide-pens`、`wmf-embedded-emf.recovered` 各 1。合计 24+26+8+2+5+3 = 68 个，与指标变化的 68 行完全对应。
- s8→s9 的 14 个：`emfrec-{fillrgn,floodfill,framergn,paintrgn,palette-index,path-flatten,path-widen}`、`pattern-fill-rect-mono`、`pattern-fill-roundrect-mono`、`rop3-grid-hatch`、`rop3-grid-pattern-mono`、`rop3-hatch-styles`、`rop3-patblt-hatch`、`wmf-embedded-emf.recovered`。
- s9→s10 的 14 个：`emfrec-fillrgn`、`emfrec-palette-dib`、`emfrec-palette-index`、`emfrec-setdibits`、`raster-blit-rotated`、`rop3-grid-hatch`、`rop3-grid-pattern-color`、`rop3-grid-pattern-mono`、`rop3-grid-solid`、`rop3-hatch-styles`、`rop3-patblt-hatch`、`rop3-stretch-sampling`、`rop3-stretchblt`、`rop3-stretchdibits`。
- s12→s12b 的 6 个变化行（按 CSV 除 `renderMs` 外所有列逐项对比；首版回退被修正，其中 `emfrec-path-widen` 顺带首次改善、`emfrec-path-flatten` 略升 0.145，其余 4 行回到 s11 记录值）：

| 文件 | meanAbs s12→s12b | IoU s12→s12b | gt16 s12→s12b | gt48 s12→s12b | 其他 |
|---|---|---|---|---|---|
| `emfrec-path-abort` | 44.8887→15.7433 | 0.9358→0.9421 | 7927→4721 | 6238→2074 | 回到 s11 记录值；`renderNonWhite` 15059→14457（s11 为 14457） |
| `emfrec-path-flatten` | 33.8075→33.9525 | 0.7943→0.7943 | 15458→15490 | 13251→13284 | s12 与 s11 记录值相同；s12b 反而略升（32 个 gt16 像素、33 个 gt48 像素），并非“恢复”，s11 记录的 33.8075 仍更优；相较 s8（37.7911 / 0.9401）两者都仍是回落（§11.2）。s13 才改善到 21.2836 |
| `emfrec-path-widen-outline` | 49.3776→20.2253 | 0.9413→0.946 | 12681→8568 | 9067→4007 | maxAbs 255→239；`renderNonWhite` 22003→21436；回到 s11 记录值，s13 保持 |
| `emfrec-path-widen` | 65.4326→42.5986 | 0.8407→0.8398 | 29841→21455 | 26401→17230 | s12 保持 s11 的 65.4326/0.8407；s12b 实际是首次改善（meanAbs/gt16/gt48 均下降，IoU 0.8407→0.8398 微降，`renderNonWhite` 38782→37853）；相较 s8（65.5582 / 0.9387 / gt48 27336）IoU 仍低（§11.2） |
| `raster-paths` | 23.808→14.9378 | 0.9526→0.9548 | 9446→7925 | 6205→4102 | maxAbs 240→239；`renderNonWhite` 26653→26375；回到 s11 记录值，s13 保持 |
| `sample-clip-gdi` | 23.8909→22.8709 | 0.8437→0.8476 | 10799→10500 | 10299→10000 | 回到 s11 记录值（`renderNonWhite` 64099→63800），s13 才大幅改善 |

- s12b→s13 的 4 个变化行（4 行均有改善；`emfrec-path-abort` 仅诊断减少，像素指标不变）：

| 文件 | meanAbs s12b→s13 | IoU s12b→s13 | gt16 s12b→s13 | gt48 s12b→s13 | 诊断 | 状态 |
|---|---|---|---|---|---|---|
| `emfrec-path-abort` | 15.7433（不变） | 0.9421（不变） | 4721（不变） | 2074（不变） | 1→0 | major-diff（不变） |
| `emfrec-path-flatten` | 33.9525→21.2836 | 0.7943→0.8984 | 15490→11930 | 13284→9565 | 1→0 | major-diff（不变）；maxAbs 255→252 |
| `emfrec-path-widen` | 42.5986→32.359 | 0.8398→0.9172 | 21455→18843 | 17230→14060 | 1→0 | major-diff（不变） |
| `sample-clip-gdi` | 22.8709→0.3214 | 0.8476→0.9901 | 10500→606 | 10000→2 | 1→0 | major-diff→near；maxAbs 255→53 |

- s12/s12b→s13 的状态迁移仅 1 条：`sample-clip-gdi` major-diff→near；其余 854 个文件状态不变。s12→s12b 状态无变化。
- 跨全量 s1→s13 的变化行数无法从磁盘重算（s1 原始 CSV 已不在磁盘），只能沿用上文 s1→s11 的 547 行。相对 s11 记录值，s12 有 5 行变差（见上表），s12b 修正后 4 行回到 s11、`emfrec-path-flatten` 停留 33.9525（比 s11 的 33.8075 略差）、`emfrec-path-widen` 改善到 42.5986；到 s13 时相对 s11 仍保持差异的只有 `emfrec-path-flatten`、`emfrec-path-widen`、`sample-clip-gdi`、`emfrec-path-abort`（诊断）4 行，其余 851 行的指标列与 s11 记录值一致。（s11 原始 CSV 不在磁盘，这里的“一致”指与报告 §10.2/§10.4 记录的 s11 值对照；其中 `emfrec-path-flatten` 的 s11 记录值 33.8075 与 s12 的 33.8075 一致，而 `emfrec-path-abort` 等若干 s11 值来自 s11 报告表格。）
- 状态迁移（同口径）：compare 族 s1→s2 `{play-error→major-diff 1, major-diff→minor-diff 1}`；s2→s3 `{play-error→render-blank 14, play-error→major-diff 124, parse-error→major-diff 40, play-error→minor-diff 2}`；s3→s4、s4→s5 各 `{play-error→major-diff 1}`；s5→s6 `{major-diff→minor-diff 1}`（`compat-widemirror-dot-p4-u`）。s5~s13 中 compare2 族 s5→s6 同一条（`compat-widemirror-dot-p4-u` major→minor）；s6→s7、s8→s9、s9→s10、s10→s11、s11→s12、s12→s12b 无状态变化；s7→s8 `{parse-error→major-diff 5}`；s12b→s13 `{major-diff→near 1}`（`sample-clip-gdi`）。
- 跨全量 s1→s11（`compare_s1.csv` 对 `compare2_s11.csv`，列 `status,meanAbs,maxAbs,pixGt16,pixGt48,fgIou,renderNonWhite,outW,outH` 至少一项变化）共 **547 行**，其中绝大多数是 s1 未出图的 188 个文件与指标发生变化的文件；跨口径的 s1→s11 状态迁移按列出的全部变化计数（共 191 行），包含 4 个 pen 样本的归类差异（§11.4），不应把它们当作像素变化。同族 s1→compare_s6 的状态迁移为 `play→render-blank 14, play→major-diff 126, parse→major-diff 40, play→minor-diff 3, major→minor-diff 1`（184 行）：3 个 play→minor 为 `compat-widemirror-dot-p3-m`、`-p3-u`、`-p4-u`，major→minor 为 `gpx-rec-save-restore`。

### 10.4 代表样例指标（基线 vs 最终）

s11 指标取 `compare2_s11.csv`（历史记录值，原始文件已不在磁盘）；s12/s12b/s13 指标取仍保留的 `compare2_s12.csv`、`compare2_s12b.csv`、`compare2_s13.csv` 实测值；基线/中间值注明轮次与口径。`非白` = `renderNonWhite`，`gt48` = `pixGt48`，`gt48%` = `pixGt48Pct`，`IoU` = `fgIou`。

**P0 / P1 与早期修复**

| 样例 | 阶段 | 输出 | 非白 | meanAbs | maxAbs | gt16 | gt48 | gt48% | IoU |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|
| `gpx-rec-save-restore` | s1（compare）major-diff | 159x99 | 5732 | 33.7025 | 254 | 3675 | 3501 | 22.2413 | 0.5779 |
|  | s2 起（compare2 s11）minor-diff | 159x99 | 6417 | 1.5252 | 165 | 535 | 280 | 1.7788 | 0.9708 |
| `gpx-rec-hatch-rotated` | s1 play-error（超时 12s） | — | — | — | — | — | — | — | — |
|  | s2 起（s11）major-diff | 159x99 | 5917 | 47.8651 | 255 | 11244 | 8351 | 53.0525 | 0.3227 |
| `emfrec-palette-index` | s1 play-error（Reserved） | — | — | — | — | — | — | — | — |
|  | s4（compare）major-diff | 221x119 | 24049 | 21.0482 | 255 | 8412 | 7021 | 26.6968 | 0.9625 |
|  | s11 major-diff | 221x119 | 24107 | 20.6782 | 255 | 8462 | 6579 | 24.6027 | 0.95 |
| `emfrec-polydraw16` | s4 play-error（POLYDRAW） | — | — | — | — | — | — | — | — |
|  | s5 major-diff | 200x159 | 28296 | 15.4433 | 240 | 10745 | 4177 | 13.0531 | 0.9454 |
|  | s11 major-diff | 200x159 | 28431 | 13.2256 | 239 | 10060 | 3448 | 10.775 | 0.9499 |

`emfrec-palette-index` 的主要差异来自 `REALIZEPALETTE` 未实现（设备调色板映射），s10 对调色板 DIB/索引消费有少量改善但仍 major-diff。`emfrec-polydraw16` 进入渲染后 s6 起稳定在 gt48 3448、IoU 0.9499（剩余差异属抗锯齿/边缘与路径细节）。

**宽笔 / 镜像宽笔（compare2 s5→s6，s11 未再变）**

| 样例 | IoU s5→s6 | meanAbs s5→s6 | 备注 |
|---|---|---|---|
| `compat-playback-r34-wide7` | 0.4857→0.8309 | 29.8034→11.4883 | 大幅改善 |
| `compat-playback-r107-wide7` | 0.642→0.8766 | 15.9444→6.7595 | |
| `compat-playback-id-wide7` | 0.5738→0.8524 | 23.7923→10.5842 | |
| `compat-playback-r21-wide7` | 0.7683→0.9286 | 9.7522→4.2541 | |
| `compat-playback-r32x11-wide7` | 0.6065→0.8441 | 17.1633→6.6091 | |
| `compat-playback-r43-wide7` | 0.6435→0.8649 | 16.5831→8.1875 | |
| `compat-playback-id-wide3` | 0.7772→0.9488 | 6.2808→4.5311 | |
| `compat-playback-r34-wide3` | 0.7088→0.9045 | 11.1481→5.0686 | |
| `compat-playback-r32x11-wide3` | 0.8243→0.8709 | 6.0778→4.5625 | |
| `compat-playback-{r21,r107}-wide3` | 0.8709→0.9008 / 0.8299→0.8616 | — | 小幅改善 |
| `compat-playback-mx-id-wide3` | 0.4388→0.5849 | — | |
| `compat-playback-mxy-r34-wide3` | 0.4513→0.6219 | — | |
| `compat-playback-my-r34-wide3` | 0.4135→0.5792 | — | |
| `compat-playback-mx-r107-wide3` | — | 13.8798→14.8926（略升） | 少数未改善 |
| `compat-widemirror-ellipse-p4-u` / `p3-u` | 0.656→0.8044 / 0.7528→0.8169 | 21.1018→17.0443 | 镜像仍仅部分缓解 |
| `compat-widemirror-line-p3-m,u` | 0.2598/0.26→0.5178/0.5138 | — | 未根治 |
| `compat-widemirror-line-p4-m,u` | 0.1996/0.1975→0.5579/0.597 | — | 未根治 |
| `compat-widemirror-poly3-p3-m` / `poly3-p4-u` | 0.4601→0.6513 / 0.3715→0.6854 | — | |
| `compat-widemirror-poly4-p4-m,u` | 0.3935/0.3934→0.6743/0.6977 | — | |
| `compat-widemirror-hline-p4-u` | 0.2799→0.4563 | — | |
| `compat-widemirror-dot-p3-m` | 0.0994→0.3904 | 2.1282→1.474 | 非白 300→1200 |
| `compat-widemirror-dot-p4-u`（唯一 major→minor） | 0.0713→0.5491 | 3.9669→3.117 | 非白 300→2700 |
| `emf-roundrect-mode-adv-wide` / `compat-wide` | 0.8446→0.98 / 0.8414→0.9796 | 15.1884→6.6778 / 14.8124→6.5057 | |
| `raster-wide-pens` / `raster-wide-extra` | 0.9219→0.9477 / 0.798→0.8024 | 34.018→23.79 / 77.1174→74.6298 | extra 仍高 |
| `emfrec-polypolyline16` | 0.9335→0.9445 | 18.9047→13.0628 | |
| `wmf-embedded-emf.recovered`（非 MS-EMF） | 0.8641→0.8708 | — | 后续 s9 回落 |

**INSIDEFRAME（compare2 s5→s6→s7；s7 后未再变，s11 同 s7）**

| 样例 | s5 meanAbs / IoU / 非白 / gt48% | s6 第一版 meanAbs / IoU / 非白 / gt48% | s7 起 meanAbs / IoU | 结论 |
|---|---|---|---|---|
| `emf-insideframe-arc` | 32.2799 / 0.1221 / 2016 / 16.2389 | 37.7772 / 0.3855 / 17067 / 18.8256（过冲） | 4.33 / 0.8683 | 显著改善 |
| `emf-insideframe-chord` | 27.0235 / 0.7727 / 21456 / 21.554 | 32.5078 / 0.7282 / 34860 / 18.7699 | 4.73 / 0.9444 | 显著改善 |
| `emf-insideframe-ellipse` | 33.1285 / 0.887 / 39304 / 29.3862 | 55.512 / 0.7133 / 55506 / 32.5576 | 6.2929 / 0.9568 | 显著改善；s11：439x179、非白 40424、maxAbs 255、gt16 5476、gt48 3866（4.8924%） |
| `emf-insideframe-pie` | 27.0612 / 0.7642 / 20776 / 21.3946 | 32.2708 / 0.7244 / 34222 / 18.5472 | 4.67 / 0.943 | 显著改善 |
| `emf-insideframe-roundrect` | 41.6647 / 0.8709 / 49134 / 34.9949 | 62.6883 / 0.7285 / 64595 / 37.6386 | 8.49 / 0.9596 | 显著改善 |
| `emf-insideframe-rect` | 97.5151 / 0.4122 / 51144 / 61.1033 | 89.6475 / 0.5207 / 66230 / 57.4139 | 未修（仍居中描边） | 仍差 |
| `emf-insideframe-polygon` | 45.9912 / 0.5765 / 22086 / 28.8483 | 7.2449 / 0.9302 / 36358 / 5.4459 | 未专门修（保持居中描边；改善主要来自同批其他修复） | 仍差但已接近 |
| `emf-insideframe-scaled` | 83.3332 / 0.2731 / 63395 / 49.8921 | 86.415 / 0.3605 / 93042 / 50.4889 | s7 仅记录 84.25 / 0.3143 | 仍差 |

**区域记录（s7 parse-error → s8 出图；s8→s11）**

| 样例 | 输出 | s8 非白 / meanAbs / IoU / gt48 | s11 非白 / meanAbs / IoU / gt48（gt48%） |
|---|---|---|---|
| `emfrec-fillrgn-scaled` | 200x162 | 26400 / 35.9014 / 0.9231 / 11386 | 同 s8（35.142%）；带“非轴对齐/负缩放区域”诊断，仍未支持 |
| `emfrec-fillrgn` | 260x169 | 40757 / 25.8814 / 0.9622 / 10510 | 40540 / 16.7702 / 0.9601 / 7903（17.8801%） |
| `emfrec-framergn` | 260x169 | 39468 / 13.9602 / 0.9472 / 4982 | 39468 / 12.7635 / 0.9472 / 4715（10.6674%） |
| `emfrec-invertrgn` | 179x89 | 14042 / 35.5458 / 0.9226 / 5095 | 同 s8（31.6263%） |
| `emfrec-paintrgn` | 260x89 | 21441 / 21.9116 / 0.9478 / 4928 | 21441 / 20.9795 / 0.9478 / 4366（18.4531%） |

**hatch / ROP3 / SETDIB（s8→s9→s10/s11）**

| 样例 | s8 meanAbs / IoU / gt48 / 非白 | s11 meanAbs / IoU / gt48 / 非白 | 变化 |
|---|---|---|---|
| `rop3-grid-hatch` | 81.1616 / 0.8498 / 35469 / 42779 | 31.0687 / 0.9368 / 21395 / 45772 | s9 略差(81.7524)→s10 大幅改善 |
| `rop3-grid-solid` | 80.3757 / 0.8518 / 36046 / 42779 | 18.6253 / 0.9499 / 11436 / 46363 | s10 大幅改善 |
| `rop3-grid-pattern-color` | 79.1416 / 0.8519 / 36854 / 42779 | 40.4062 / 0.9257 / 29249 / 45228 | s10 改善 |
| `rop3-grid-pattern-mono` | 81.6863 / 0.8522 / 35886 / 42779 | 39.2354 / 0.941 / 24616 / 45977 | s9 微降(80.748)→s10 大幅改善 |
| `rop3-hatch-styles` | 75.279 / 0.9126 / 6741 / 8875 | 45.1217 / 0.9126 / 4817 / 8875 | s9 改善(59.0093)→s10 再改善；非白/IoU 不变 |
| `rop3-patblt-hatch` | 15.3731 / 0.936 / 5971 / 44123 | 12.2985 / 0.9363 / 4785 / 43780 | s9 略差(16.1506)→s10 改善 |
| `rop3-stretch-sampling` | 28.0029 / 0.9485 / 5968 / 17521 | 23.1146 / 0.9485 / 5106 / 17521 | s10 改善；非白/IoU 不变 |
| `rop3-stretchblt` | 45.4399 / 0.9278 / 10088 / 21692 | 24.6751 / 0.9468 / 6394 / 21697 | s10 大幅改善 |
| `rop3-stretchdibits` | 59.5352 / 0.9169 / 9440 / 14530 | 40.5224 / 0.9383 / 6592 / 14660 | s10 改善 |
| `emfrec-setdibits` | 96.69 / 0.8098 / 22432 / 23325（s11 基线对照 s1：95.6643 / 0.8355 / 21684 / 23325） | 94.6994 / 0.8099 / 21288 / 23328 | s10 轻微改善，仍差 |
| `emfrec-palette-dib` | 34.026 / 0.9305 / 5534 / 15898 | 34.0844 / 0.9291 / 5526 / 15874 | s10 轻微 mixed |
| `raster-blit-rotated` | 37.419 / 0.9304 / 18936 / 50102 | 37.1746 / 0.9312 / 18889 / 50144 | s10 轻微改善 |
| `emfrec-fillrgn` / `emfrec-palette-index` | 见上 | s11 16.7702 / 20.6782 | s10 小幅改善 |

`rop3-grid-*` 类仍 major-diff：ROP3 真值表与不透明采样已实现，但参考图是 3x 超采样缩小后的图案/网点，1x 直接渲染的图案相位与边缘仍不同；`emfrec-setdibits` 的 32bpp/掩码/行映射细节与参考的差异也未完全消除。

**s9 起出现且截至 s11 未恢复的指标回落（compare2 s8 → s11）**

| 样例 | s8 非白 / meanAbs / IoU / gt48（gt48%） | s11 非白 / meanAbs / IoU / gt48（gt48%） | 说明 |
|---|---|---|---|
| `emfrec-floodfill` | 6445281 / 85.1719 / 0.4544 / 8423166（61.4572%） | 15158 / 45.3945 / 0.0 / 5911032（43.1281%）；输出 4479x1439、gt16 5948372 | 最严重：填充出的前景从约 644 万像素降到 1.5 万，IoU 归零，但 gt48 仍约 591 万（非白像素的定义是 min(R,G,B)<250，大片浅色差未被计入“非白”却计入 gt48）；s1 为 play-error。原因待查（与 s9 对 floodFill/hatch/调色板解析的改动同批） |
| `emfrec-path-flatten` | 34670 / 37.7911 / 0.9401 / 14514（36.6895%） | 28370 / 33.8075 / 0.7943 / 13251（33.4968%） | IoU 明显回落 |
| `emfrec-path-widen` | 44156 / 65.5582 / 0.9387 / 27336（57.4757%） | 38782 / 65.4326 / 0.8407 / 26401（55.5098%） | IoU 回落；该文件 s1 为 parse-error（region Bounds），s5 时 IoU 0.9319 |
| `pattern-fill-rect-mono` | 18310 / 45.3795 / 0.9653 / — | 16055 / 49.0653 / 0.8464 / 8338（42.8007%） | meanAbs 与 IoU 均变差 |
| `pattern-fill-roundrect-mono` | 18379 / 47.8359 / 0.9661 / — | 15866 / 52.002 / 0.834 / 8722（44.7718%） | 同上 |
| `wmf-embedded-emf.recovered` | 18467 / 49.2051 / 0.8708 / 11078（34.7676%） | 12628 / 34.2581 / 0.6284 / 8796（27.6057%） | 非 MS-EMF 范围，仅随批记录 |
| `emfrec-palette-dib` | 15898 / 34.026 / 0.9305 / 5534 | 15874 / 34.0844 / 0.9291 / 5526 | 轻微 mixed |

这些回落集中在 s9 首次出现（s5~s8 对应值稳定），s10 未使其恢复；属于本轮修复引入/暴露的回归，必须在后续优先排查（见 §11.2）。其中 `emfrec-floodfill` 的参考 PNG 是第三方渲染器输出而非 Windows GDI 实拍（§2.3），判断其“正确外观”需先核对参考与 GDI 行为，但同一参考下 s8→s9 的自身指标恶化是客观事实。

**s13 后复核结论（详见 §11.2）**：上表 5 个回落样本中，`emfrec-floodfill`、`pattern-fill-rect-mono`、`pattern-fill-roundrect-mono` 已定性为**假回归**——s8 的错误/退化输出（未解析调色板与图案、把整张画布涂满或整片涂黑）在 `compare2.py` 口径下碰巧得分更高，s9 起的实现方向正确，无需回滚；改用 3x 中心抽样口径后 s13 明显优于 s8（见 §11.2 数据）。`emfrec-path-flatten`、`emfrec-path-widen` 的 s8→s13 IoU 差距仍待单独核对。`wmf-embedded-emf.recovered` 非 MS-EMF 范围，`emfrec-palette-dib` 为轻微 mixed，均不属回归。

**s12~s13 路径录制 / `SELECTCLIPPATH` / `WIDENPATH` 专项（保留 CSV 实测，s11/s12/s12b/s13）**

| 样例 | s11（记录值） | s12 首版 | s12b | s13 | s13 其他实测 |
|---|---|---|---|---|---|
| `sample-clip-gdi`（emf） | major-diff，meanAbs 22.8709 / IoU 0.8476 / gt16 10500 / gt48 10000；带 `SELECTCLIPPATH` 诊断 | major-diff，23.8909 / 0.8437 / 10799 / 10299 | major-diff，22.8709 / 0.8476 / 10500 / 10000 | **near**，meanAbs 0.3214 / IoU 0.9901 / gt16 606 / gt48 2（0.0027%），maxAbs 53，诊断 0 | 299x250，非白 53800，`renderMs` 4；路径裁剪从“拒绝并报告”变为真实像素后，差异从整片前景错位收敛到边缘/采样级残留 |
| `emfrec-path-abort`（emfrec） | major-diff，15.7433 / 0.9421 / gt16 4721 / gt48 2074；诊断 1 | major-diff，44.8887 / 0.9358 / 7927 / 6238（首版回退） | major-diff，15.7433 / 0.9421 / 4721 / 2074；诊断 1 | major-diff，像素指标与 s12b 相同；诊断 1→0 | 200x79，非白 14457；`ABORTPATH` 丢弃路径后不再报未实现，像素本就未受首版之外的裁剪影响 |
| `emfrec-path-flatten`（emfrec） | major-diff，33.8075 / 0.7943 / 15458 / 13251；诊断 1 | major-diff，33.8075 / 0.7943 / 15458 / 13251（与 s11 记录值相同）；诊断 1 | major-diff，33.9525 / 0.7943 / 15490 / 13284（比 s12 略升 0.145）；诊断 1 | major-diff，meanAbs 21.2836 / IoU 0.8984 / gt16 11930 / gt48 9565（24.18%），maxAbs 252，诊断 0 | 221x179，非白 28370（s12/s12b）→31965（s13）；较 s8 回落值（37.7911 / 0.9401 / gt48 14514）仍有差距，但 s13 已明显优于 s11 |
| `emfrec-path-widen`（emfrec） | major-diff，65.4326 / 0.8407 / 29841 / 26401；诊断 1 | major-diff，同 s11（65.4326 / 0.8407 / 29841 / 26401） | major-diff，42.5986 / 0.8398 / 21455 / 17230；诊断 1 | major-diff，meanAbs 32.359 / IoU 0.9172 / gt16 18843 / gt48 14060（29.56%），maxAbs 255，诊断 0 | 239x199，非白 41265；较 s8（65.5582 / 0.9387 / gt48 27336）meanAbs 与 gt48 已优、IoU 仍略低（0.9172 vs 0.9387） |
| `emfrec-path-widen-outline`（emfrec） | major-diff，20.2253 / 0.946 / gt16 8568 / gt48 4007；无诊断 | major-diff，49.3776 / 0.9413 / 12681 / 9067；maxAbs 255（首版显著恶化） | major-diff，20.2253 / 0.946 / 8568 / 4007；maxAbs 239 | 与 s12b 相同（20.2253 / 0.946 / gt16 8568 / gt48 4007，16.70%） | 200x119，非白 21436；首版回退已完全消除 |
| `raster-paths`（raster） | major-diff，14.9378 / 0.9548 / 7925 / 4102 | major-diff，23.808 / 0.9526 / 9446 / 6205；maxAbs 240 | major-diff，14.9378 / 0.9548 / 7925 / 4102；maxAbs 239 | 与 s12b 相同（14.9378 / 0.9548 / 7925 / 4102，14.24%） | 240x119，非白 26375；首版回退已完全消除 |
| `emfrec-fillrgn-scaled`（emfrec） | major-diff，35.9014 / 0.9231 / 16746 / 11386；诊断 1 | 同 s11 | 同 s11 | 同 s11（meanAbs 35.9014 / IoU 0.9231 / gt16 16746 / gt48 11386，35.14%）；仍带 Raster 区域诊断 | 200x162，非白 26400；本轮路径裁剪不影响非轴对齐缩放区域，未处理 |
| `emfrec-cliprgn-mapped`（emfrec） | — | — | — | major-diff，meanAbs 29.6805 / IoU 0.9424 / gt16 11835 / gt48 10674（30.00%），诊断 0 | 221x159，非白 32115；裁剪区映射变换的既有近似，本轮未变 |
| `sample-gradient-clip`（emf） | minor-diff（s1 起） | 同 s11 | 同 s11 | minor-diff，meanAbs 2.9648 / maxAbs 177 / gt16 10554 / gt48 367（0.3848%）/ IoU 0.9741，诊断 0 | 319x299，非白 56928；EMF+ 渐变+裁剪，非 GDI `SELECTCLIPPATH`，未受本轮影响 |
| `emf-roundrect-mode-adv-null`（emf） | minor-diff（s6 起） | 同 s11 | 同 s11 | minor-diff，meanAbs 0.9847 / maxAbs 159 / gt16 3271 / gt48 1503（1.0459%）/ IoU 0.9547，诊断 0 | 479x299，非白 41089；`ROUNDRECT` 入路径后填充/描边仍有个位数边缘差 |

结论：相对 s11 记录值，s12 首版在 5 个路径相关样本上造成回退（`emfrec-path-abort`、`emfrec-path-flatten`、`emfrec-path-widen-outline`、`raster-paths`、`sample-clip-gdi`；`emfrec-path-widen` 保持 s11 的 65.4326）。s12b 修正了其中 4 个（全部回到 s11 记录值），`emfrec-path-widen` 在 s12b 首次改善到 42.5986，`emfrec-path-flatten` 则停在 33.9525（比 s11/s12 的 33.8075 略差 0.145）。s13 在 `emfrec-path-flatten`、`emfrec-path-widen`、`sample-clip-gdi` 上取得实质改善，并使 4 个样本的诊断清零；`emfrec-path-widen-outline` 与 `raster-paths` 最终为 s11 记录值（首版回退已消除），`emfrec-fillrgn-scaled` 不变。路径类剩余差异主要来自描边/加宽的几何近似、曲线展平精度与抗锯齿缺失，而非裁剪逻辑缺失。

**未改善的 hatch 样本（s1→s11 指标未变）**：`gpx-rec-hatch`（159x99，非白 12720，meanAbs 49.0719，maxAbs 255，gt16 11724，gt48 8533，gt48% 54.2088，IoU 0.9062）与 `gpx-rec-hatch-origin`（159x99，非白 12720，meanAbs 49.0768，gt48 8529，gt48% 54.1833，IoU 0.9081）仍 major-diff；`gpx-rec-hatch-rotated` 见 §10.4 首表。这三者主要由 EMF+ 画刷/阴影颜色与旋转相位造成，既有 GDI BS_HATCHED 修复未覆盖，颜色/密度/旋转差异待查。

### 10.5 s13 残留状态清单

以下清单与数值均由 `D:\emf\_batch_harness\compare2_s13.csv` 逐行统计。各档 `meanAbs` 汇总：major-diff 766 个均值 37.852、中位 28.4704；minor-diff 28 个均值 1.8287、中位 1.4788；render-blank 58 个均值 21.7602、中位 13.097；identical 1 个 0.2569；near 1 个 0.3214；both-blank 1 个 0。

- **identical 1**：`gpx-lin-preset5-huge`（159x99，非白 15741，meanAbs 0.2569，maxAbs 2，IoU 1.0，gt16 0，gt48 0，诊断 0；与 s1 相同）。
- **near 1（s13 新增档）**：`sample-clip-gdi`（299x250，非白 53800，meanAbs 0.3214，maxAbs 53，gt16 606，gt48 2，gt48% 0.0027，IoU 0.9901，诊断 0）。s11/s12b 记录为 major-diff（meanAbs 22.8709，gt48 10000），s13 实现 `SELECTCLIPPATH` 路径裁剪后大幅改善；残留为极少量边缘/采样差异，非结构性缺失。
- **both-blank 1**：`codec-jpeg-12bit-playback`（279x179，诊断 1：EMF+ object type 5 未解码；参考本身无前景）。
- **render-blank 58**：compat 38 = `compat-ellipses-{mx,mxy,my}-r{12,34,43,107}-{cosmetic,dot,null}` 共 36 + `compat-widemirror-ellipse-p3-m`、`-p4-m` 2（负视口范围镜像问题，P2-2 未根治；比 s1 的 24 个增加是因为原先 114 个 compat 为 play-error，现可出图后其中更多负视口样本被判为全白）；grad 12 = `grad-path-focus-{0-50,100-25,25-100,50-0}` 及 `-ellipse-`、`-triangle-` 变体（EMF+ object type 1 未解码）；gpx 6 = `gpx-fillpath-winding`、`gpx-pen-inset-multiwind-aa`、`gpx-pen-inset-multiwind-aliased`、`gpx-metafile-scaled`、`gpx-rec-fillregion`、`gpx-rec-fillregion-aa`；codec 2 = `codec-jpeg-arith-prog-420-dri2-playback`、`codec-jpeg-arithmetic-playback`。与 s11 的名单完全相同（s12/s12b/s13 未改变任何文件的黑白状态）。
- **minor-diff 28**（gt48% < 2%）：compat 9（`compat-playback-{id,r107,r21,r32x11,r34,r43}-null`、`compat-widemirror-dot-p3-m`、`-p3-u`、`-p4-u`）；pen 8（`pen-axis-scale-1x4-w4`、`pen-axis-scale-2x3-w4`、`pen-custom-id`、`pen-id`、`pen-rotate45`、`pen-skew-horizontal`、`pen-translate`、`pen-zero-scale4x1`）；text 5（`text-escapement-playback__text-escpb-{arial,couriernew,segoeui,tahoma,timesnewroman}-12`）；emf 3（`emf-roundrect-mode-adv-null`、`emf-roundrect-mode-compat-null`、`sample-gradient-clip`）；gpx 3（`gpx-clipregion`、`gpx-rec-multiformat-ignored`、`gpx-rec-save-restore`）。名单与 s11 相同。其中前 2 个 pen 样本的归类属对齐口径差异（§11.4）；`compat-playback-*-null` 与 12pt text 的 minor 仍是“笔画少导致 gt48 低”，不代表字形或镜像已正确。
- **major-diff 766** 类别分布：compat 215、plus 149、gpx 106、emfrec 92、textx 62、grad 40、pen 25、raster 19、text 15、emf 12、rop3 9、rotate 6、pattern 5、effect 2、rop2 2、textpb 2、codec 1、image 1、skew 1、texture 1、wmf 1（合计 766）。相对 s11 仅 `emf` 类由 13 降为 12（`sample-clip-gdi` 升入 near），其余类别数量不变。

### 10.6 结论对比（s1 → s13）

表中 s13 数字为 `compare2_s13.csv` 实测；s1 与 s11 数字为历史记录值（原始文件已不在磁盘）。

| 指标 | s1 基线 | s11（记录值） | s13（实测） | 说明 |
|---|---:|---:|---:|---|
| 成功出图 PNG | 667 | 855 | 855 | +188，错误归零；s8 起稳定 855 |
| parse-error + play-error | 45 + 143 | 0 | 0 | P0 + P1-1/2/3 + POLYDRAW16 + P2-1 修复 |
| 卡死/超时 | 1（12s 超时，实际约 6 分钟/9.4 GB） | 0 | 0 | s2 起卡死消失；全量渲染合计 s1 17574 ms → s2 5147 ms（最大 445 ms）；s8 因 floodfill 出图升至 7045 ms（最大 1646 ms）；s11 合计 11420 ms（最大 455 ms）；s13 合计 12283 ms（最大 474 ms `effect-blur-expanded`），s12b 11794 ms，无退化性变化 |
| identical | 1 | 1 | 1 | 仅 `gpx-lin-preset5-huge` |
| near | —（无此档） | —（无此档） | 1 | s13 新增：`sample-clip-gdi` 由 major-diff 迁移而来（meanAbs 22.8709→0.3214，gt48 10000→2） |
| minor-diff | 24 | 28 | 28 | compat 6→9（原 play-error 的 3 个镜像 dot 样本出图后归入 minor）；gpx 2→3（`gpx-rec-save-restore` 由 major 改善）；pen 数量仍为 8，但 s1 口径含 `pen-scale4x1-dash(-aa)`，s11/s13 口径换为 `pen-axis-scale-*-w4` 2 个（§11.4 对齐口径差异，非新增） |
| major-diff | 597 | 767 | 766 | 主要是原 188 个未出图样本现进入渲染后的重分类与大量既有 EMF+ 差异；s13 较 s11 仅减少 1（`sample-clip-gdi`） |
| render-blank | 44 | 58 | 58 | compat 24→38（原 114 个 play-error 中更多负视口样本现可出图并暴露为全白），其余 grad 12/gpx 6/codec 2；s13 名单与 s11 相同 |
| `Diagnostics()` 条数/文件 | 1261 / 172 | 1266 / 177 | 1262 / 173 | s13 减少 4 条 `SELECTCLIPPATH` 未实现诊断；剩余 7 类全部为功能未实现的提示性诊断，无致命错误 |

结论：s2~s11 消除了**全部解析/回放错误**与阻断性卡死，使 855 个文件均可跑完并产出图像，并对宽笔、INSIDEFRAME（5 类几何）、区域记录、hatch/mono/FloodFill、ROP3/PatBlt/Stretch/SETDIB 扫描线做了实质性实现或修正，部分样本指标大幅改善。s12~s13 在此基础上实现了 `BEGINPATH…ENDPATH` 录制期语义、`SELECTCLIPPATH` 真路径裁剪与 `WIDENPATH` 环绕填充：`sample-clip-gdi` 由 major-diff（meanAbs 22.87、gt48 10000）提升为 near（meanAbs 0.3214、gt48 2、IoU 0.9901），`emfrec-path-flatten`、`emfrec-path-widen` 的 meanAbs/IoU/gt48 显著改善，4 个路径样本的诊断清零；同时修正了 s12 首版引入的回退（s12b）与后续的展平/加宽精度问题（s13），最终 `emfrec-path-widen-outline`、`raster-paths` 回到 s11 记录值且无任何文件指标劣于 s11。但相对参考图，s13 仍仅 1 个 identical、1 个 near、28 个 minor-diff、766 个 major-diff、58 个 render-blank（另有 1 个 both-blank），剩余差异的主体是 EMF+ 渐变色/对象未实现、EMF+ 效果与相对坐标/裁剪、负视口镜像、字体近似等基线已定位但尚未修的架构性缺口，以及 s9 引入的若干指标回落（经 s13 后复核，`emfrec-floodfill`、`pattern-fill-*-mono` 为 s8 退化输出得分更高的假回归，s9 起正确；`emfrec-path-flatten`/`emfrec-path-widen` 虽已明显改善，IoU 仍略低于 s8，待单独核对，见 §11.2）。不能宣称已达到与参考渲染器像素一致。

### 10.7 单元测试、静态检查与台账校验（s13 收尾复核）

在最终工作区（s13 全量渲染之后未再改动生产代码与测试，仅编辑本报告、路线图与台账）实际执行：

- `go test -count=1 -run 'TestProtocolCoverage' -v .` → `--- PASS: TestProtocolCoverageLedger (8.92s)`、`--- PASS: TestProtocolCoverageManifestCompletionState (0.02s)`、`--- PASS: TestProtocolCoverageValidationRejectsBadEvidence`（5 个子用例），`ok github.com/jilieryuyi/go-emf 9.480s`，退出码 0。
- `go test -count=1 ./...` → `ok github.com/jilieryuyi/go-emf 15.962s`，全部通过（顶层 `func Test*` 共 536 个：此前 509 个 + 本轮新增 27 个；文档与路线图收尾后最终复跑 `ok github.com/jilieryuyi/go-emf 11.463s`，耗时波动属正常）。
- `go vet ./...` → 无输出、退出码 0；`gofmt -l clip_expr.go clip_path_expr_test.go clip_path_mask_test.go clip_path_stream_test.go clip_path_widen_test.go clip_path_renderer_test.go records_play.go path.go raster.go dc.go records_play_geom.go` → 无输出。仓库内既有的 `dib.go`、`device_render.go`、`floodfill_test.go`、`testutil_test.go` 仍出现在 `gofmt -l` 中（CRLF 行尾与既有格式差异，属预先存在，不在本轮整文件改写）。
- 新增测试文件与顶层测试：`clip_path_mask_test.go` 4 个（`TestClipPathMaskBitIndexing`、`TestClipPathMaskGeometry`、`TestClipPathMaskDegenerate`、`TestClipPathMaskCache`）；`clip_path_widen_test.go` 6 个（`TestClipPathWidenPointSet`、`TestClipPathInPathAppendsClearWidened`、`TestClipPathEndAndAbortState`、`TestClipPathWidenFillUnion`、`TestClipPathWidenConsumingRecordsResetState`、`TestClipPathWidenSaveRestore`）；`clip_path_expr_test.go` 9 个（`TestClipPathExprEffectiveNode`、`TestClipPathExprCombineNode`、`TestClipPathExprPathClipRegion`、`TestClipPathExprOffsetClipNode`、`TestClipPathExprBoundsAndAllows`、`TestClipPathExprCacheInvalidation`、`TestClipPathExprDeviceClipQueries`、`TestClipPathExprDCCloneAndSaveRestore`、`TestClipPathExprLegacyCompatRecords`）；`clip_path_stream_test.go` 5 个（`TestClipPathStreamRecordingDrawsNothing`、`TestClipPathStreamSelectClipPathRaster`、`TestClipPathStreamClipCombinationAndState`、`TestClipPathStreamWidenClip`、`TestClipPathStreamTransformsAndScale`）；`clip_path_renderer_test.go` 3 个（`TestClipPathRendererBackendFillStroke`、`TestClipPathRendererBackendClipIgnored`、`TestClipPathRendererVectorSVGAndRaster`）。另在既有 `clip_records_test.go`、`records_play2_test.go`、`poly_playback_test.go` 中把原先期望 `SELECTCLIPPATH` 报“未实现/按 UnsupportedPolicy 拒绝”的断言改为新的路径裁剪语义（`TestClipRecordsSelectClipPathPolicy`、`TestClipRecordsFullStream`、`TestPlayRecordClipAndState` 等）。
- `docs/protocol-coverage.json`：仅同步本轮相关的 3 条记录（`MS-EMF:record:65` `EMR_FLATTENPATH`、`66` `EMR_WIDENPATH`、`67` `EMR_SELECTCLIPPATH`）：补登记 `clip_expr.go` 与 5 个新测试文件及 27 个新测试名，并按现实现重写 notes（旧 notes 中“只登记并按 UnsupportedPolicy 报告/全流测试期望诊断”的描述已不符合现状）；`67` 的 `structureStatus` 由未审计改为结构完成，语义与测试状态仍为未审计，`65`/`66` 三状态保持原值。其余条目未改，既有台账校验规则未被放宽。

**s13 后复核补充（§11.2 回落定性，仅新增测试与文档，无生产代码改动）**：

- 新增 `floodfill_brush_test.go`，顶层测试 536 → 539 个，全部为完整 `Parse/Play` wire 流回放（`crdPlay`，ssScale=1，要求 0 诊断）：`TestExtFloodFillPlaybackResolvesBrushAndAreaPaletteIndex`（区域色与实色画刷 `ColorRef.Reserved=0x01` 经 `resolveColor` 按调色板解析）、`TestExtFloodFillPlaybackHatchBrushUsesBackgroundColorAndOrigin`（hatch 画刷取 DC 前景/背景色并遵守 `SETBRUSHORGEX`）、`TestExtFloodFillPlaybackMonoBrushUsesBackgroundAndTextColors`（`opaque`/`transparent` 子用例：set 位→`bkColor`，clear 位→`textColor` 或 `BK_TRANSPARENT` 保留底色）。三者锁定 s9 起的正确行为，防止回退到 s8 的未解析调色板/图案输出。
- `docs/protocol-coverage.json`：仅同步 3 条相关记录的 `testFiles`/`testNames`/`notes`（`MS-EMF:record:39` `EMR_CREATEBRUSHINDIRECT` 登记 hatch 回放测试；`53` `EMR_EXTFLOODFILL` 登记 3 个新测试并补记 s9 起的取色/采样语义；`93` `EMR_CREATEMONOBRUSH` 登记 mono 回放测试），三状态保持未审计，校验规则未放宽。
- 验证：`gofmt -l floodfill_brush_test.go` 无输出；`go vet ./...` 无输出；`go test -count=1 -run 'TestProtocolCoverage' .` 通过；`go test -count=1 ./...` 全部通过。因未改生产代码，库二进制与 s13 全量输出（`D:\emf\_batch_out\s13`、`compare2_s13.csv`）仍为当前口径，未重跑 855 全量。

**s14 全量重跑验证（2027-01-02，当前 HEAD `c77c979`，无任何代码改动）**：

- 重建：用当前仓库重新 `go build` 仓库外 harness（`D:\emf\_batch_harness\emfbatch.exe`，5,288,960 字节，MD5 口径哈希 `48F2C9F2…`；s13 旧二进制已另存为同目录 `emfbatch_s13.exe`，5,251,584 字节，哈希 `A438F24A…`，两者不同仅因构建时间戳/元数据，源码未变）。
- 渲染：`.\emfbatch.exe -scale 1 -write -out D:\emf\_batch_out\s14 -json D:\emf\_batch_out\results_s14.json -timeout 12` → `total 855 files, ran 855 in 1m9.69s`，退出码 0；`s14\` 下 855 张 PNG；`parseErr/playErr/panic` 均为 0，诊断 1262 条 / 173 文件（与 s13 相同）。
- 对比：`python compare2.py D:\emf\_batch_out\results_s14.json D:\emf\_batch_out\s14 D:\emf\_batch_out\compare2_s14.csv` → `major-diff 766 / render-blank 58 / minor-diff 28 / both-blank 1 / identical 1 / near 1`，与 s13 分类计数完全一致。
- 与 s13 逐项核对：`compare2_s14.csv` 与 `compare2_s13.csv` 855 行同键，除 `renderMs`（851 行不同，属计时波动）外**所有列逐行完全一致**；`s14\*.png` 与 `s13\*.png` 855 个文件 MD5 **全部相同（0 个不同）**；`results_s14.json` 与 `results_s13.json` 除 `renderMs` 外无任何字段差异。
- 关键样本 s14 实测（与 s13 记录值一致）：`emfrec-floodfill` major-diff 4479x1439、非白 15158、meanAbs 45.3945、gt16 5948372、gt48 5911032、IoU 0.0、诊断 0；`pattern-fill-rect-mono` major-diff 161x119、非白 16055、meanAbs 49.0653、gt48 8338、IoU 0.8464；`pattern-fill-roundrect-mono` major-diff 161x119、非白 15866、meanAbs 52.002、gt48 8722、IoU 0.834；`emfrec-path-flatten` major-diff 221x179、非白 31965、meanAbs 21.2836、gt48 9565、IoU 0.8984；`emfrec-path-widen` major-diff 239x199、非白 41265、meanAbs 32.359、gt48 14060、IoU 0.9172；`sample-clip-gdi` near 299x250、meanAbs 0.3214、gt48 2、IoU 0.9901；`gpx-lin-preset5-huge` identical 159x99、meanAbs 0.2569、maxAbs 2、gt16 0、gt48 0、IoU 1.0；`codec-jpeg-12bit-playback` both-blank、诊断 1。
- 回归测试复跑：`go test -count=1 -run 'TestExtFloodFillPlayback' -v .` → 3 个测试（含 `opaque`/`transparent` 子用例）全部 PASS，`ok 0.560s`；`go test -count=1 ./...` → `ok 9.172s` 全部通过。
- 结论：当前 HEAD 的批量渲染结果与 s13 逐字节一致，复核结论（3 个假回归、s9 起正确）在全量口径下复现；s14 产物归档于 `D:\emf\_batch_out\s14\`、`results_s14.json`、`run_s14.log`、`compare2_s14.csv`，未覆盖 s12/s12b/s13 历史快照。

## 11. 未修复项、已知取舍与后续建议

### 11.1 仍未修复的缺陷（按影响，s13 现状）

1. **EMF+ 核心对象与渐变（P2-3/P2-4，影响最大）**：`grad-path-focus-*` 12 个仍 render-blank（object type 1 未解码，12 文件 12 条诊断）；type 2（自定义线帽，2 文件 14 条：`gpx-rec-customcap`、`gpx-rec-customcap-aa`）、type 3（Path，4 文件 20 条：`gpx-clippath-winding`、`gpx-fillpath-winding`、`gpx-pen-inset-multiwind-aa`、`gpx-pen-inset-multiwind-aliased`）、type 5（JPEG，3 文件 3 条：2 个全白 + 1 个 both-blank）仍报解码诊断。EMF+ 路径渐变颜色/聚焦/focus、线性渐变 gamma/sigma、颜色混合与翻转角度失真未处理，grad 出图 40 个全部 major-diff；`gpx-lin-sigma`、`gpx-lin-gamma`、`grad-path-rect-blend-clamp` 等仍是 §5 最差样本。s11→s13 这些诊断的条数、文件与状态均未变化。
2. **EMF+ Effect、TS Graphics、相对坐标/容器/裁剪、半透明及合成（P2-5/P2-6/P2-7）**：`EmfPlusDrawImagePoints` 的 1210 条“effect flag set without serialized effect”诊断（149 文件：effect 2 个 + plus 147 个）未消除，模糊/HSL/亮度对比度等效果与扩边尺寸未实现；`gpx-rec-tsgraphics` 的压缩记录/TS 状态几何错误、`gpx-rec-relative`、`gpx-rec-container`、`gpx-rec-tsclip(-state)`、曲线类 gpx 样本、`SetCompositingMode`/半透明 alpha（参考含 alpha 0/128）均未修；EMF+ 文本抗锯齿/网格适配模式仍被忽略。s11→s13 未变化（effect 2 仍为 major-diff）。
3. **P2-2 负视口/镜像范围**：s6 的宽笔/cosmetic 修复只使部分镜像样本缓解（`compat-widemirror-dot-p4-u` 升为 minor，若干 ellipse/line/poly 有改善），未定位根因；38 个 compat 仍 render-blank（36 个 ellipses + 2 个 widemirror-ellipse），大量负范围 compat 仍 major-diff，最差样本（如 `compat-rects-r12o-dot`、`compat-playback-mx-id-null`）指标未实质改变；`compat-playback-*-null` 仍停在 s1 的 minor 档。s12~s13 未触及，清单与 s11 相同。
4. **调色板设备映射**：`REALIZEPALETTE` 仍未实现（s13 诊断 2 条：`emfrec-palette-dib`、`emfrec-palette-index`）；PALETTEINDEX 仅按当前逻辑调色板或内置缺省系统调色板解析，未做 GDI 设备调色板匹配/最近色映射；`emfrec-palette-dib`（32bpp DIB 消费）、`emfrec-palette-index` 仍 major-diff。`emfrec-setdibits` 仍与参考有差距，SETDIB 的某些位深/掩码/行映射仍需核对。
5. **区域与路径裁剪的残余**：`SELECTCLIPPATH` 已在 s12~s13 由“未实现诊断”改为设备空间路径裁剪（§9、§10.4），4 条 `SELECTCLIPPATH` 诊断清零，`sample-clip-gdi` 由 major-diff 升为 near（meanAbs 0.3214、gt48 2、IoU 0.9901、maxAbs 53）；但仍有残余：
   - `emfrec-path-flatten`、`emfrec-path-widen`、`emfrec-path-widen-outline`、`emfrec-path-abort`、`raster-paths` 仍为 major-diff（s13 meanAbs 分别为 21.2836、32.359、20.2253、15.7433、14.9378），差异来自描边/加宽几何近似、曲线展平精度与抗锯齿缺失（§10.4）；`emfrec-path-flatten`、`emfrec-path-widen` 的 IoU 仍略低于 s8（§11.2）。
   - `emfrec-fillrgn-scaled` 的非轴对齐/负缩放 Raster 区域仍被诊断拒绝（仅整块跳过；s13 仍 meanAbs 35.9014、IoU 0.9231、1 条 Raster 区域诊断）；`emfrec-cliprgn-mapped`（29.6805/0.9424）、`emfrec-fillrgn` 等区域帧/映射/图案填充仍近似；`sample-gradient-clip`、`emf-roundrect-mode-adv-null` 仍 minor-diff。
   - 路径裁剪实现本身的近似与矢量后端不消费裁剪，见 §11.3。
6. **hatch/pattern/笔的纹理**：`gpx-rec-hatch`、`-origin`、`-rotated` 的颜色/密度/旋转差异未查清；EXTCREATEPEN 的 hatch/pattern 纹理笔仍按笔色实色近似（契约 `TestExtCreatePenRenderPatternAndHatchStaySolid` 保留）；BS_HATCHED 的 Hatch 6..11（HS_SOLIDCLR..HS_DITHEREDBKCLR）仍为前景实色近似；pattern-fill 单色样本（`pattern-fill-rect-mono`、`pattern-fill-roundrect-mono`）经 s13 后复核已定性为假回归：s8 忽略 mono 图案画成纯黑是错误输出，s9 起按 1bpp 图案着色方向正确，剩余差异来自参考按 raw 设备分辨率绘制 mono 图案（§2.3）与库 1px 描边画成 2 逻辑 px 厚（§11.2、§11.3），不再列为待修缺陷。
7. **INSIDEFRAME 未完整**：仅椭圆、圆角矩形、弧/弦/扇形按内描边语义绘制；`emf-insideframe-rect`、`-polygon` 仍居中描边，`emf-insideframe-scaled` 仍差（IoU 约 0.31、meanAbs 约 84），需核对缩放/负尺寸/变换组合。
8. **其它 P2/P3**：`emfrec-ca-*` 颜色管理/光照图表（仍无诊断、静默近似，根因未取证）；`emfrec-gradient-tri` 的 EMR_GRADIENTFILL、`emfrec-alphablend-sweep` 的 EMR_ALPHABLEND、`gpx-texture-clamp` 纹理 clamp、`gpx-metafile-scaled`/`gpx-rec-fillregion(-aa)` 空白未修；PS_ALTERNATE 与内置虚线/cap/join/miter 的精确几何、pen line caps（`pen-anchor-*`、`pen-scale3-dash`）等仍为近似；字体/文字（text/textx/textpb）是架构性近似，需先确定目标是否为 GDI 字形一致；`wmf-embedded-emf.recovered` 不属 MS-EMF 范围。
9. **恢复出图不等于正确**：188 个原错误文件进入渲染后多被归为 major-diff（加 58 render-blank 等），说明 P1 修复只是解除误拒，它们暴露的真实渲染差异需按上述条目继续处理。

### 11.2 s9 引入或暴露的指标回落（s13 后复核：3 个已定性为假回归，2 个待查）

> 复核方法（仅取证与补测试，**未改动任何生产代码**）：重读 s8 源码快照（`D:\emf\_batch_out\s8src`）、用归档的 s8 二进制重渲染三样本、用 `dump` 逐记录转储 `emfrec-floodfill.emf`（74 条，含 73 条记录与 EOF）与 `pattern-fill-rect-mono.emf`（281 条），核对 s13 输出 PNG 与参考 PNG 的颜色直方图，并另做“参考按 3x 整数块中心抽样到逻辑像素”（每 3x3 块取中心 raw 像素）与 s13 1x 直出的逐像素对比，排除 `compare2.py` 缩放口径的干扰。结论：`compare2.py` 下 s8 得分更高，是因为 s8 的错误/退化输出（未解析调色板与图案、把整张画布涂满或整片涂黑）碰巧与“参考被等比放大/降采样成灰阶”后的前景更重合，属**假回归**；s9 起的实现方向正确，不应回滚。已补 3 个回放级回归测试锁定正确行为（见本节末）。

- `emfrec-floodfill`（**假回归，s9 起正确**）：
  - 文件头 `bounds (0,0,4479,1439)`、`frame (0,0,5130,3500)`、设备 2560x1440、`offBits 597000 / cbBits 336000` 超出 1700 字节的文件本体，属夹具头字段异常；但 Bounds 是文件真实值，库 `OutputSize` 按 Bounds 等比缩小是既有契约（§11.3），批量 harness 因此得到 4479x1439 画布，逻辑坐标 1:1 映射，实际图形只占左上约 215×145 逻辑像素（探针以 `-w 663 -h 453` 渲染得 663x213，非白仍为 15158）。
  - s8 的 `floodFill` 用未解析调色板的 `brushColorAt`（直接取 `ColorRef.RGBA()`，忽略 `Reserved=0x01` 的调色板索引）把整张 4479x1439 画布涂满，非白 6,445,281 = 4479×1439 是退化泄漏；s9 改为 `resolveColor` + `brushSampleAt` + `paintBrushPixel` 后只涂实际区域，非白 15,158，输出 7 种颜色与参考完全一致。
  - `compare2.py` 用 `s = 663/4479 = 0.148` 把参考放大到 4479x3060 再白底补到 4479x3060，与仅 1439 高的输出严重错位，因此 IoU 0.0、gt48 约 591 万（43.13%）、gt16 约 594.8 万均为对齐失真，不是渲染缺陷。
  - 改用 3x 中心抽样口径（参考 663x453 → 221x151）与 s13 左上 221×151 对比：`meanAbs 9.64`、`gt48 1506`（占 33371 像素的 4.5%）、`maxAbs 255`、差异像素 1506。残余差异全部可归因于既有笔描边近似与参考口径（§2.3、§11.3）：(a) 库把 width=0/1 的笔描边画成 2 逻辑 px 厚（s13 纯黑 1822 像素 vs 参考 457；s13 的 1400 个黑点中 628 紧邻参考黑、772 为加粗外扩；椭圆/矩形/对角线/菱形轮廓均如此，填充边界随之偏移约 1px，红 -225、黄 -264、紫 -33、绿 -38）；(b) 参考为 3x 超采样，线宽 1 raw px = 1/3 逻辑 px 且带抗锯齿，中心抽样时细边框时有时无（如 rect2 右边框 raw x=642 不在 3k+1 采样列上），35 个参考黑点在 s13 为红/白。均为既有近似，非 s9 引入，非洪泛逻辑缺陷。
  - 已补回归测试：`TestExtFloodFillPlaybackResolvesBrushAndAreaPaletteIndex`（区域色与画刷均为 `PALETTEINDEX`）、`TestExtFloodFillPlaybackHatchBrushUsesBackgroundColorAndOrigin`、`TestExtFloodFillPlaybackMonoBrushUsesBackgroundAndTextColors`（均走完整 Parse/Play wire 流）。
- `pattern-fill-rect-mono`、`pattern-fill-roundrect-mono`（**假回归，s9 起正确**）：
  - s8 忽略 mono 图案，把整个图案区域画成纯黑（错误）；s9 起按 `CREATEMONOBRUSH` 的 1bpp 图案渲染：set 位→`bkColor` 白、clear 位→`textColor` 黑（`BK_OPAQUE`），占空比 25%、菱形点阵、周期 8 逻辑 px，与记录语义一致。
  - 参考是 3x 超采样，但 mono 图案在 raw 设备分辨率绘制（周期 8 raw px ≈ 2.67 逻辑 px、白点宽 2 raw px）；经 LANCZOS/BOX 降采样 3 倍后点阵被平均成灰阶斑驳（参考 3x3 块非均匀数：rect 11080、roundrect 11610），与 s13 的 8 逻辑 px 周期不可逐像素对齐。`compare2.py` 口径下 s8 纯黑前景面积更大、碰巧 IoU 更高（0.9653/0.9661 vs 0.8464/0.834）。
  - 中心抽样口径下 s13 明显优于 s8：`pattern-fill-rect-mono` s13 `meanAbs 10.51 / gt48 1371`，s8 `40.53 / 3626`；`pattern-fill-roundrect-mono` s13 `10.17 / 1330`，s8 `43.59 / 3841`（原点抽样 s8/s13 均约 49.5，说明 s8 的“高分”仅来自对齐口径）。
  - 残余真实小差异：参考顶部条纹在 raw x=108..117 处有 1 raw px 接缝相位异常（参考自身瑕疵）；库把 1px 矩形/圆角矩形描边画成 2 逻辑 px 厚（s13 边框位于逻辑 19-20/138-139/98-99，参考 raw 59-61/418-420/298-300 ≈ 逻辑 19.67-20.33/139.33-140/99.33-100），与 `emfrec-floodfill` 同源的既有描边近似。
  - 已补回归测试：`TestExtFloodFillPlaybackMonoBrushUsesBackgroundAndTextColors`（`opaque` 与 `transparent` 两个子用例，锁定 set→bkColor、clear→textColor 或 `BK_TRANSPARENT` 保留底色、brush origin 平铺）。
- 上两条原“待排查”判断作废：无需修改 `hatch.go`/`dc.go`/`raster.go`，`compare2.py` 的 IoU/gt48 对细笔描边与 mono/hatch 图案样本只作粗信号（§2.3）。
- `emfrec-path-flatten`、`emfrec-path-widen`：s9 起从 s8 的 IoU 0.9401/0.9387 降至约 0.79/0.84；s12~s13 实现了 `BEGINPATH…ENDPATH` 录制期语义、`SELECTCLIPPATH` 真路径裁剪与 `WIDENPATH` 环绕填充后已明显改善（s13 实测：`emfrec-path-flatten` meanAbs 21.2836、IoU 0.8984、gt48 9565、非白 31965；`emfrec-path-widen` meanAbs 32.359、IoU 0.9172、gt48 14060、非白 41265；均仍 major-diff），但 IoU 仍低于 s8（0.9401/0.9387），且两者 s13 的非白像素数（31965/41265）也低于 s8 记录值（34670/44156），不能视为回落已根除。s9 的根因（hatch/DIB 图案/alpha 采样与 insideframe 路径改动可能改变了路径描边/填充外观）仍需隔离；剩余差异来自描边/加宽几何近似（无端帽/连接/斜接/虚线，逐段四边形加宽）、曲线展平精度（8 段三次贝塞尔）与抗锯齿缺失。**尚未核对 s8 的路径填充是否同样因未解析 mono/hatch 而碰巧得分更高，保留为待查项。**
- `emfrec-path-abort`、`emfrec-path-widen-outline`、`raster-paths`、`sample-clip-gdi`：s12 首版曾回退（`emfrec-path-abort` meanAbs 44.8887、`emfrec-path-widen-outline` 49.3776、`raster-paths` 23.808、`sample-clip-gdi` 23.8909），s12b/s13 已修正：前三者回到 s11 记录值（15.7433/20.2253/14.9378），`sample-clip-gdi` 在 s13 进一步升为 near（0.3214）；`emfrec-path-abort` 仅诊断由 1 清零，像素与 s12b 相同。这些不属 s9 回落，但同属路径样本，保留在此供追踪。
- `wmf-embedded-emf.recovered`：非范围样本，仅记录；`emfrec-palette-dib` 轻微 mixed。
- s8→s9 曾一度变差但 s10 已明显改善的 `rop3-grid-hatch`、`rop3-patblt-hatch` 不需单独回滚，保留 s10 ROP3 实现即可。

### 11.3 已知取舍与后端/契约限制

- **SETDIB 扫描线调色板的约定不完全一致**：`dib_scanlines.go decodeSetDIBRows` 对 bpp≤8 按 `min(1<<bpp, clrUsed)` 分配调色板，只读入头内实际存在的条目；缺失项保留零值 `color.RGBA{}`（A=0），`drawDIBScanlines` 原样写 RGBA、不混合 alpha、不跳过 A=0；而像素索引 ≥ `len(palette)` 时回退不透明纯黑 `color.RGBA{A:255}`。这与 `dib.go` 整图 `decodeBMPUncompressed` 的缺项/回退颜色约定并不完全一致，是本地刻意保留并显式测试的取舍（`setdib_test.go` 的 `TestSetDIBPaletteClampAndTruncation`，含“truncated palette stays raw zero RGBA end to end”断言）；若后续统一约定，需同步修改两处与测试。
- **Raster 的 GM_COMPATIBLE 行映射**：`SETDIBITSTODEVICE` 的 `delta=cys-hh+ys` 与 `rclBounds.Left<0 && !topDown` 下移一行等行为是依据本地核对到的 GDI 参考渲染器观测得出，并非逐句规范推导；`xDest/yDest/rclBounds.Right/Bottom` 当前不参与行落点。这些由 `setdib_test.go` 的独立 oracle 锁定，后续如发现与真实 GDI 不符需成组调整。
- **后端差异**：上述 hatch/mono/DIB 图案、ROP3、扫描线 SETDIB、INSIDEFRAME 语义只在纯 Go `RasterDevice` 上实现；矢量/RenderBackend/记录型后端（`device_render.go`、`testutil_test.go` 的 recDevice）保留近似：`drawDIBScanlines` 为记录/空操作，`patBltROP3` 仅识别 0x00 黑/0xFF 白/0x55 反色/0xAA no-op、其余按当前画刷实色填充，`stretchROP` 直接 `drawDIB`（忽略 ROP/画刷），hatch/mono/图案笔不绘制，`SVG` 对 EXTCREATEPEN 的纹理笔仍按笔色实色描边。`dcBrushColors` 仅区分 BK_OPAQUE/BK_TRANSPARENT（零值 bkMode 按 OPAQUE）。这些是既有契约与本地取舍，不应被理解为全后端已实现。
- **路径录制、裁剪与加宽（s12~s13）的本地取舍与限制**：
  - 矢量/RenderBackend 后端完全不消费 EMF 裁剪：`device_render.go` 的 `fillPath` 仅按 `dc.path.widened` 选择非零环绕，不读取矩形/表达式/路径裁剪；`RenderBackend`/SVG 输出不携带任何 clip 区域（新增测试 `TestClipPathRendererBackendClipIgnored`、`TestClipPathRendererVectorSVGAndRaster` 固化了既有契约）。路径裁剪语义只在纯 Go `RasterDevice` 上生效。
  - Raster 路径裁剪掩码对每个像素仅在像素中心（`x+0.5, y+0.5`）单点采样，无抗锯齿/覆盖率；`clipMask` 中任一顶点为 NaN/Inf 时退化为空掩码；旋转/剪切变换下裁剪表达式中的 rect 节点以轴对齐包围盒（AABB）近似，裁剪路径快照在 `SELECTCLIPPATH` 时固化为浮点设备坐标、不随之后的变换移动，而 rect 节点随变换重算；`fillPath` 的路径环经 `mapPoints` 向零截断取整，与裁剪路径的浮点设备坐标精度不一致。
  - `WIDENPATH`：`playWidenPath` 用向零截断、每段独立四边形近似（无端帽/连接/斜接，不处理虚线笔样式），NULL 笔仍按宽度 1 加宽；曲线展平为 8 段后逐段生成四边形；忽略 world/window 旋转或非均匀缩放对法向的影响；`widened` 状态由后续绘图记录清除，`fillPath` 对 widened 强制非零环绕。Raster `strokePath` 仍为逐段方帽折线近似；`fillEllipse`/`fillRoundRect` 走 `fillPolygon`/`fillRingsScanMode`，读 `polyFillMode` 而不读 widened。
  - 入路径的录制：`ROUNDRECT`/`ELLIPSE`/`ARC`/`CHORD`/`PIE` 已支持 `inPath` 写入 pending path；`SETPIXELV` 在 `inPath` 时例外地仍立即绘制；开放的 `ARC`/`POLYLINE` 入路径时按闭合区域参与裁剪；`ABORTPATH` 丢弃并清 `widened`，`FILLPATH`/`STROKEPATH`/`STROKEANDFILLPATH` 消费后复位路径状态；`SELECTCLIPPATH` 不消费当前路径。`EXTSELECTCLIPRGN` 的空 RgnCopy 会清 `clipExpr`/`clip` 但保留旧 `metaSet`/`metaClip`；`SETMETARGN` 在表达式裁剪生效时为 no-op；无界裁剪下 `SELECTCLIPPATH` 的 OR/XOR/DIFF 组合仍走 `clipUnsupported`。
  - 以上均为本地实现取舍与已知精度上限，不应理解为与 GDI 路径裁剪/加宽逐像素等价。
- **1x 直出 vs 参考超采样**：本轮回归仍走 `NewRasterDevice + Parse + Play`（scale=1），参考为第三方 3x/4.5x 缩小图；ROP3/hatch/pattern 的图案周期与相位差异、抗锯齿边缘差在 1x 路径下不可能完全消除，gt48/meanAbs 只作相对信号。
- **细笔描边厚度与位置（既有近似，s13 后复核量化）**：库把 width=0/1 的 cosmetic 笔描边画成 2 逻辑像素厚（`strokePath` 逐段方帽折线近似等），相对于参考的 1 raw px（≈1/3 逻辑 px）线宽，外扩约 1 逻辑 px，并使填充边界随之偏移约 1px。`emfrec-floodfill`（s13 纯黑 1822 vs 参考 457，1400 个黑点中 772 个为加粗外扩）、`pattern-fill-rect-mono`/`pattern-fill-roundrect-mono`（边框逻辑 19-20/138-139/98-99 vs 参考约 19.67-20.33/139.33-140/99.33-100）的残余差异均属此类，非洪泛或 mono 图案着色逻辑缺陷。
- **参考的 mono 图案与条纹接缝**：第三方参考把 1bpp mono 图案按 raw 设备分辨率绘制（周期 8 raw px、白点宽 2 raw px），降采样 3 倍后成为灰阶斑驳，与库按逻辑像素 8 px 周期平铺不可逐像素对齐；参考 `pattern-fill-*-mono` 顶部条纹在 raw x=108..117 处还有 1 raw px 接缝相位异常（参考自身瑕疵）。

### 11.4 回归口径差异：4 个 pen 样本

s5 起 `compare2.py` 用等比宽度缩放替代 `compare.py` 的双轴独立拉伸，两族 CSV 对以下 4 个 pen 样本的 `status` 分类不同（其余 851 个一致）；这 4 个文件的 PNG 哈希从首次出图到 s11 完全不变（`pen-scale4x1-dash(-aa)` 自 s1 起 MD5 前缀 `5547d6a6f0`；`pen-scale4x1(-aa)` `814d2b3d`；`pen-scale4x1-diagonal` `d30b93a6`；`pen-axis-scale-1x4-w4` 自 s3 起 `b67c7210b7`、`pen-axis-scale-2x3-w4` 自 s3 起 `a90bb4eb26`），且 `compare2_s12.csv`、`compare2_s12b.csv`、`compare2_s13.csv` 中这 4 个文件的 `status`、alignScale、meanAbs、pixGt48、fgIou、renderNonWhite 与 s11 记录值逐项一致（`pen-scale4x1-diagonal` 在三份 CSV 中三轮亦完全相同），即**分类差异仅由对齐口径与样本尺寸小造成，不是渲染回归**：

| 样本 | compare 族（s4~s6） | compare2 族（s5~s13） | 指标对照 |
|---|---|---|---|
| `pen-axis-scale-1x4-w4` | major-diff | **minor-diff** | compare（s6）：输出 863x916、非白 8109、meanAbs 7.66、gt48 25240、IoU 0.086；compare2（s11，s12~s13 实测同值）：alignScale 3.007、meanAbs 3.5691、gt48 12224、IoU 0.3757 |
| `pen-axis-scale-2x3-w4` | major-diff | **minor-diff** | compare（s6）：863x873、非白 21420、meanAbs 6.1809、gt48 19833、IoU 0.4656；compare2（s11，s12~s13 实测同值）：alignScale 3.007、meanAbs 2.695、gt48 9914、IoU 0.6672 |
| `pen-scale4x1-dash-aa` | **minor-diff** | major-diff | compare（s6）：115x99、非白 202、meanAbs 2.1032、gt48 87、IoU 0.4306；compare2（s11，s12~s13 实测同值）：alignScale 2.6087、meanAbs 8.0047、gt48 480、IoU 0.0 |
| `pen-scale4x1-dash` | **minor-diff** | major-diff | compare（s6）：115x99、非白 202、meanAbs 2.2604、gt48 82、IoU 0.419；compare2（s11，s12~s13 实测同值）：alignScale 2.6087、meanAbs 8.4971、gt48 564、IoU 0.0 |

因此：报告 §10 的 s1→s11 状态迁移中 `parse-error→minor-diff` 的 2 个（`pen-axis-scale-*`）与 `minor-diff→major-diff` 的 2 个（`pen-scale4x1-dash*`）是跨口径假变化，应剔除；`compare_s6` 的 minor 名单含 `pen-scale4x1-dash(-aa)` 而不含 `pen-axis-scale-*`，`compare2_s11` 相反。后续回归应固定使用 compare2 口径并保留同一套参考缩放。

### 11.5 后续建议（优先级，s13 之后）

1. **§11.2 回落已复核 3 项，剩余 2 项待查**：`emfrec-floodfill`、`pattern-fill-*-mono` 已定性为 s8 退化输出得分更高的假回归，s9 起正确，不回滚、无需改 `hatch.go`/`dc.go`/`raster.go`，并已补 3 个回放级回归测试（`floodfill_brush_test.go`）；`emfrec-path-flatten`/`emfrec-path-widen` 在 s13 已改善但 IoU 仍略低于 s8，需先核对 s8 的路径填充是否也因未解析 mono/hatch 而碰巧得分高，再结合剩余几何近似（描边/加宽、展平精度、抗锯齿）收尾。
2. **EMF+ 渐变与对象解码**（type 1/2/3/5、路径渐变裁剪与 focus、gamma/sigma、渐变翻转、Effect 与扩边）：影响 plus 149、grad 52、effect 2 等约 200 个 major-diff/render-blank，是剩余差异最大来源；可先用 `gpx-lin-gamma`（IoU=1.0 的纯颜色问题）与 `grad-path-focus-*`（全白）作为最小复现。
3. **P2-2 负视口镜像**：以 38 个 compat render-blank（尤其 `compat-ellipses-*-cosmetic/dot/null` 的镜像椭圆）与 `compat-widemirror-line-*`、`compat-rects-r12o-dot` 为回归集，定位窗口/视口负扩展与反向包围盒在椭圆/路径/宽笔描边中的裁剪与镜像符号。
4. **EMF+ 相对坐标/容器/TS Graphics/裁剪/合成、文本抗锯齿模式**：继续按 P2-6/P2-7 的复现样本推进；半透明输出需先决定是否保留 alpha。
5. **调色板与区域能力**：实现 `REALIZEPALETTE` 或明确其诊断语义；补 Raster 区域负缩放/旋转支持（`emfrec-fillrgn-scaled` 仍被诊断拒绝）；继续核对 `emfrec-setdibits`、`emfrec-palette-dib`。
6. **路径裁剪与加宽的精度收尾**：如需更高一致性，可优先补 Raster 裁剪掩码的抗锯齿/覆盖率采样、曲线展平精度与 GDI 差分、`WIDENPATH` 的端帽/连接/斜接/虚线与旋转剪切下的法向；Raster `strokePath` 的方帽折线近似与 `fillEllipse`/`fillRoundRect` 忽略 widened 也需对齐；若矢量/RenderBackend 也需要裁剪，须另立契约（当前 `TestClipPathRendererBackendClipIgnored` 固化“忽略”行为）。可选独立改进项：**1px 笔描边的厚度/位置**（当前 2 逻辑 px 且外扩 1px，导致 `emfrec-floodfill`、`pattern-fill-*-mono` 等样本的边框与填充边界偏移），需与参考的 1 raw px + AA 口径一起评估，并同步更新受影响的既有描边测试。
7. **hatch 阴影与 INSIDEFRAME 收尾**：查清 `gpx-rec-hatch*` 的颜色/密度/旋转差异属于参考相位还是实现偏差；补 RECTANGLE/POLYGON16 与 scaled 的 INSIDEFRAME；明确 EXTCREATEPEN 纹理笔是否要实现真实图案描边（需改既有契约测试），并同步更新 `docs/protocol-coverage.json` 的语义/测试状态。pattern-fill 单色样本已定性为假回归，不再列为待修项。注意台账中 `65/66/67` 仅 `structureStatus` 为结构完成，语义与测试仍未审计，后续修改需同步维护 notes 与测试链接。
8. **P3 文本/旋转/抗锯齿**：字体与真实 GDI 字形一致的成本高，先与需求方确认目标；旋转/图像/纹理/ROP2 类剩余多为超采样与边缘差异，可不在本轮继续追。
