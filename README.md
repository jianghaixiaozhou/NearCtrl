# NearCtrl

极简局域网远程控制软件（电脑端 + 手机端）。参考 RustDesk 与 CppDesk 的局域网直连思路，无需注册登录账号，无需公网中继服务器，仅通过 9 位设备 ID 与验证码（支持临时验证码和长期验证码）即可在局域网内建立远程控制。

## 核心特性

- 免账号局域网直连：启动即通过 UDP 48900 自动发现同局域网设备，也支持手动填写 IP:端口连接。
- 双验证码机制：
  - 临时验证码：6 位随机数字，支持一键刷新、独立开关，以及会话断开后自动轮换。
  - 长期验证码：用户自定义（至少 6 位），本地仅以 SHA-256 派生哈希存储，不明文落盘，支持随时启停。
- 挑战响应鉴权：连接采用随机 Nonce + HMAC-SHA256 认证，验证码不以明文在局域网传输，连续失败 5 次自动触发 30 秒冷却限流。
- 电脑端 (`desktop/`)：Go 1.23 零 CGO 单文件实现，Windows 下直接调用 GDI `BitBlt` 截屏与 `SendInput` 注入键鼠，内嵌极简本地界面，同时支持被控与控屏。
- 手机端 (`mobile/`)：Android Kotlin + Jetpack Compose 极简控制端，自动扫描局域网电脑，支持触摸转鼠标（单击、双击、长按右键、拖动、滚轮）、文字输入与常用快捷键栏。

## 目录结构

- `desktop/`：电脑端（Go 服务端、被控引擎、UDP 发现、内嵌极简 Web UI）
- `mobile/`：手机端（Android Kotlin + Jetpack Compose 控制端）
- `.github/workflows/ci.yml`：GitHub Actions 流水线（电脑端测试与跨平台编译、安卓端单元测试与 APK 打包、Tag 自动发布 Release）

## 快速开始

### 电脑端

```bash
cd desktop
go test -v -race ./...
go run .
```

启动后会自动打开本地控制台 `http://127.0.0.1:48901`，显示本机 9 位设备 ID、临时验证码和长期验证码设置，同时扫描并列出局域网内其他在线设备。

### 手机端

使用 Android Studio 打开 `mobile/` 目录，或直接从 GitHub Actions 构建产物下载 `NearCtrl-android-debug.apk` 安装到手机。确保手机与电脑处于同一局域网后，选择设备或输入 9 位 ID 及验证码即可连接。

## 通信协议概览

- 发现端口：UDP `48900`（`beacon` 周期广播 / `discover` 主动探测）
- 控制端口：TCP `48901`（WebSocket `/ws/remote`）
- 鉴权流程：Host 下发 32 字节随机 `nonce` → Client 计算 `K = SHA256(device_id + ":" + code)` 并回传 `HMAC-SHA256(K, nonce)` → Host 校验临时码或长期码哈希。
- 画面帧格式：二进制帧 `[0x01][uint16 width][uint16 height][JPEG bytes]`。
