# 字体许可与用途

这三个字体文件由 Google Fonts 官方仓库的 OFL 字体生成子集，修改后的文件使用项目别名。版权声明与完整许可分别保存在相邻 `*-OFL.txt` 文件中。

| 文件／CSS 别名 | 开源原字体 | 用途 |
|---|---|---|
| KanshanSerif.woff2 | Noto Serif SC，固定 500 字重 | 中文刊物标题和引文 |
| KanshanSans.woff2 | Noto Sans SC，可变字重 | 正文和界面 |
| KanshanDisplay.woff2 | Bodoni Moda，400／72pt optical size | 章节编号 |

源：[Noto Serif SC](https://github.com/google/fonts/tree/main/ofl/notoserifsc)、[Noto Sans SC](https://github.com/google/fonts/tree/main/ofl/notosanssc)、[Bodoni Moda](https://github.com/google/fonts/tree/main/ofl/bodonimoda)。使用 fontTools 的 subset、varLib.instancer 与 WOFF2 压缩生成，覆盖现有项目及 `illustrated.json` 中的字符。新增字形回落到系统字体，扩充内容后可相应更新子集。

商业参考字体 NewParis Text、SangBleu Sunrise、Didot 未包含在交付中。
