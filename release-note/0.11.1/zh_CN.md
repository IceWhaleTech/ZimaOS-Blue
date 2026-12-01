# ZimaOS Blue v0.11.1

本次更新降低了日常对话的开销，并提高了 Blue 判断何时需要使用工具的准确性。

## 下载

| 平台 | 安装包 | 下载大小 |
| --- | --- | ---: |
| macOS 桌面版 · Apple Silicon | [ZimaOS-Blue-0.11.1-macos-arm64.dmg](https://github.com/IceWhaleTech/ZimaOS-Blue/releases/download/0.11.1/ZimaOS-Blue-0.11.1-macos-arm64.dmg) | 31.93 MiB |
| macOS 桌面版 · Intel | [ZimaOS-Blue-0.11.1-macos-amd64.dmg](https://github.com/IceWhaleTech/ZimaOS-Blue/releases/download/0.11.1/ZimaOS-Blue-0.11.1-macos-amd64.dmg) | 35.03 MiB |
| macOS CLI · Apple Silicon | [blue-0.11.1-darwin-arm64.tar.gz](https://github.com/IceWhaleTech/ZimaOS-Blue/releases/download/0.11.1/blue-0.11.1-darwin-arm64.tar.gz) | 31.23 MiB |
| macOS CLI · Intel | [blue-0.11.1-darwin-amd64.tar.gz](https://github.com/IceWhaleTech/ZimaOS-Blue/releases/download/0.11.1/blue-0.11.1-darwin-amd64.tar.gz) | 33.57 MiB |
| Linux · x86_64 | [blue-0.11.1-linux-amd64.tar.gz](https://github.com/IceWhaleTech/ZimaOS-Blue/releases/download/0.11.1/blue-0.11.1-linux-amd64.tar.gz) | 46.52 MiB |
| Linux · arm64 | [blue-0.11.1-linux-arm64.tar.gz](https://github.com/IceWhaleTech/ZimaOS-Blue/releases/download/0.11.1/blue-0.11.1-linux-arm64.tar.gz) | 44.29 MiB |
| ZimaOS 模块 | [zimaos-blue.raw](https://github.com/IceWhaleTech/ZimaOS-Blue/releases/download/0.11.1/zimaos-blue.raw) | 46.66 MiB |

## 改进

- 降低简短闲聊和明确要求纯文本答复时的 token 消耗。

## 修复

- 避免将引用内容或示例误判为禁用工具的指令，确保需要工具的任务仍可正常使用工具。
- 减少将普通对话误判为图片生成请求的情况。

## 在 ZimaOS 上运行 Blue

<p align="center"><a href="https://www.zimaspace.com/cn/zimaos?utm_source=github&amp;utm_medium=referral&amp;utm_campaign=blue_zimaos&amp;utm_content=release_banner_zh"><img src="https://raw.githubusercontent.com/IceWhaleTech/ZimaOS-Blue/main/docs/assets/release/zimaos-banner.zh-CN.png" alt="ZimaOS：个人云，更简单，支持 Blue 本地 AI 智能体" width="640" /></a></p>

用 ZimaOS 搭建个人云，统一管理文件和备份，并通过 Blue 运行本地 AI 智能体。
