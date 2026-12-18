<h1 align="center">Errandry</h1>

<p align="center"><b>交给智能体一件差事，而不是你的钥匙。</b></p>

<p align="center">
一个开放协议和一个小工具，用来把你权限中有限的一小块交给 AI 智能体：<br>
只是这个文件夹，只有两个小时，只买一张低于 5 万韩元的票。由你签名，每一次操作都要检查。
</p>

<p align="center">
<a href="README.md">English</a> | <a href="README.ko.md">한국어</a> | <b>简体中文</b> | <a href="README.es.md">Español</a> | <a href="README.ja.md">日本語</a>
</p>

<p align="center">
<a href="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml"><img src="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
<img src="https://img.shields.io/badge/spec-0.1%20experimental-orange" alt="spec 0.1 experimental">
<img src="https://img.shields.io/badge/conformance-110%20vectors%2C%202%20implementations-brightgreen" alt="110 vectors, 2 implementations">
<a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
</p>

<p align="center"><img src="docs/assets/demo.gif" alt="一个按脚本运行的智能体只能读取被授权的文件夹，其余请求全部被拒绝，随后在所有者签名的限额内恰好买到一张火车票" width="900"></p>

## 问题

你让助手去买一张火车票。今天它要做到这件事，就得以你的身份登录。从那一刻起，你的密码能做的一切它都能做，
想做多久就做多久，而对面的服务分不清它和你。

服务方已经注意到了。2026 年，美国一家联邦上诉法院在 Amazon 与一家 AI 公司的诉讼中写道，争议的核心“是 Perplexity
决定不使用 user-agent 字符串”
（[判决书](https://cdn.ca9.uscourts.gov/datastore/opinions/2026/08/04/26-1444.pdf)）。一家航空公司修改了运输条款，
禁止 AI 智能体代为操作，并注明“无论乘客或其他人是否监督或批准其行为”
（[报道](https://onemileatatime.com/news/united-airlines-bans-ai-agents-protect-customers/)）。
在韩国，几周之内，Naver、Coupang、韩国铁道公社、Musinsa 和全部三家移动运营商先后封锁了同一款助手应用。
运营商给出了理由：无法确认“是否为客户本人，以及是否确实获得了授权”
（[韩文报道](https://www.ddaily.co.kr/page/view/2026120411371998928)）。

于是，智能体进入一项服务只有两条路：要么冒充你，要么被封锁。
前一条路对你不安全，服务方也看不清来的是谁。后一条路等于放弃了智能体的用处。

缺少的，其实是人们每天都在做的一件平常事：**派人跑一趟差事。** 去那里，办这件事，花费不超过这个数，
六点前回来。带上一张由负责的人写下的字条，店主可以核对这张字条。

## Errandry 是什么

**授权（grant）。** 智能体可以做什么、在哪里、最多多少、到什么时候为止，由你签名确定。
智能体无法扩大它，也无法延长它。

**执行者（enforcer）。** 守在资源前面的一方（你 Mac 上的一个文件夹，或你在某个商店的账户）
依据自己算出的事实和自己维护的计数器，把每一次操作与授权逐项核对。它从不去问模型“这样可以吗”。

**回执（receipt）。** 对你的智能体发来的每一个请求，执行者都为自己的判定签名并串成链，你可以事后查看智能体做了什么、被拒绝了什么。

它配合人们已经在用的智能体工作。任何人都可以构建智能体，不需要在任何地方注册。
智能体的密钥只证明“还是同一把密钥在请求”。它能做的一切都来自授权。

## 60 秒试用

不需要账户，不需要 API 密钥，不需要模型。只需要在 macOS 或 Linux 上安装 [Go](https://go.dev/dl/) 1.25 或更新版本。

```sh
go run github.com/LHANTAEK/errandry/cmd/errandry@latest demo
```

它会在你的机器上运行上面录制的内容：本地执行者，以及一个跑在 127.0.0.1 上的测试订票服务。
屏幕上的每一个结果都是它们做出的真实判定，没有任何模拟画面。

## 接入你的智能体

```sh
go install github.com/LHANTAEK/errandry/cmd/errandry@latest   # 安装到 $(go env GOPATH)/bin

errandry init                                      # 生成你的密钥和空状态
errandry install claude-code                       # 也可以是 codex、gemini、hermes、opencode、goose
claude mcp add --scope user errandry -- errandry mcp --agent claude-code
```

现在智能体拥有 Errandry 的工具，但没有任何授权。给它一件差事：

```sh
errandry allow claude-code read ~/Documents/meetings --for 2h
```

```text
claude-code may now, for 2h 0m:
  - list, read in ~/Documents/meetings; no dotfiles
grant g_KjOWbqgS   stop it with: errandry revoke g_KjOWbqgS
```

当智能体伸手越界时，拒绝信息会明确写出还需要什么：

```text
no_permission
The owner can allow it with: errandry allow claude-code read ~/Documents/private --for 2h
```

| 你想要 | 你输入 |
|---|---|
| 允许在某个文件夹中新建文件 | `errandry allow claude-code write ~/notes` |
| 允许不经询问替换已有文件，最多 5 次 | `errandry allow claude-code write ~/notes --overwrite 5` |
| 从存放 `.ics` 文件的文件夹读取今天的日程 | 先 `errandry calendar-source ~/calendars`，再 `errandry allow claude-code calendar today` |
| 批准一次正在等待的替换或删除 | `errandry approve` |
| 查看每个智能体现在能做什么 | `errandry status` |
| 立刻全部停止 | `errandry revoke --all` |
| 查看发生过什么 | `errandry log` |

授权默认 8 小时后失效。以点开头的文件默认不包含，需要加上 `--hidden`。在写入授权中，新建文件可以直接进行。替换或删除则要等你：智能体会收到 `approval_required`，
而 `errandry approve` 会把这一次操作连同新内容原样展示给你，然后才询问你是否批准这一次。

> **依赖它之前请先读这一段。** 在一台普通笔记本上，以你的身份运行的程序不经过 Errandry 也能接触到你的文件，
> 还能读取 Errandry 自己的密钥文件。拥有不受限制的 shell 的智能体就是这样的程序。
> Errandry 不隐瞒这一点：`errandry status` 会报告保护等级，在 0.1 中所有本地路径的等级最高是 GUARDED。
> 详见[保护等级](docs/protection-tiers.md)。

## 工作原理

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architecture-dark.svg">
  <img src="docs/assets/architecture-light.svg" alt="所有者为授权签名，智能体为每次调用签名，执行者做出判定并为回执签名。核心固定不变，绑定和规约保持开放。" width="900">
</picture>

三个问题，三把密钥。**托付了什么？** 所有者在授权上的签名回答。**是谁在请求？** 智能体在每次调用上的签名回答。
**此刻可以执行吗？** 执行者做出判定，并把判定签进回执。

“今天去釜山的 KTX 一个座位，一韩元也不许超过 49,999”这句话，在授权里会变成这样一条许可：

```json
{
  "id": "buy",
  "resource": "rail:tickets",
  "actions": ["rail.purchase"],
  "constraints": {
    "train_type":     {"op": "in",  "value": ["KTX"]},
    "to":             {"op": "eq",  "value": "BUSAN"},
    "seats":          {"op": "max", "value": 1},
    "total_krw":      {"op": "max", "value": 49999},
    "departure_date": {"op": "eq",  "value": "2026-12-19"}
  },
  "allowances": ["tickets", "spend"]
}
```

左边这些项不是智能体自己声称的数值，而是**服务方自己计算出的事实**，来自它自己发出且不可更改的报价（offer）。
`tickets` 和 `spend` 是服务方维护的计数器：购买一次，总额 49,999 韩元。
正因为如此，写下限额的人和执行限额的服务，对它的理解是一致的。

核心被有意做得很小：五种签名对象，一个由十二个有序步骤组成的判定流程。这是固定不动的底座。
在测试中，十二个请求同时争抢一张票，只有一个成功。撤销在下一个请求就生效。
把同一个操作再发一次，得到的是已记录的结果，而不是第二次购买。其余的部分是开放的上层：
新的资源类型就是一个新的规约（profile），新的传输方式就是一个新的绑定，两者都不改动核心。

## 致服务方

在你的用户账户内操作的智能体，发送的是一个普通请求，外加一个请求头。它从不持有密码或会话。

```http
POST /purchase HTTP/1.1
Errandry-Invocation: eyJhbGciOiJFUzI1NiIsImtpZCI6...

{"offer_id":"of_0001","seats":1}
```

你的用户曾在自己的账户中登记过一次公钥。这个请求头是智能体对这一确切的方法、URL 和请求体的签名，
而它所依据的授权，可以用那把公钥验证。判定由你来做。你保留以任何理由拒绝任何智能体的权利，
同时得到一份对你所放行内容的签名记录。

- [`rail/`](rail)：一个用 Go 写的测试订票服务（数据在内存中，登录是替代实现），附带场景测试
- [`verifier-node/`](verifier-node)：同一判定引擎的 Node 实现，没有任何外部依赖
- [HTTP 绑定](spec/v0.1/http-binding.md)：规范文本

## 它不做什么

- **它不能阻止提示注入。** 被劫持的智能体仍然可以做授权允许的任何事。Errandry 限制损失范围并留下证据。
- **它不判断操作的组合。** 读取一份私密文件，再发送一条被允许的消息，是两次各自被允许的操作。
- **它守不住绕开它的路。** 例如你已经登录的浏览器，或不受限制的 shell。Errandry 会逐条路径说明这一点。
- **它不证明你是谁，也不决定谁来承担责任。**
- **它没有经过外部审计。** 0.1 是实验性的。不要把它放在资金或生产数据前面。

[威胁模型](spec/v0.1/threat-model.md)列出了每一项保证、每一项非目标和每一个已知缺口。

## 为什么可以信任这份规范

参考引擎（Go）和验证器（JavaScript）出自不同的作者。第二位作者只依据规范文本工作，并且不被允许阅读第一位的代码。
两个实现都通过同一组 [110 个向量](conformance)，向量的预期结果是手工写下的。
对抗式评审和第二个实现的编写过程，在规范和参考引擎中共发现 23 个问题，全部在 0.1 之前修正。
其中一处是参考引擎里真实存在的漏洞，而它自己的测试没有发现。
完整经过见[设计依据](docs/design-rationale.md)。

两个实现都没有第三方依赖。

## 它的位置

Errandry 不是又一套智能体身份方案，也不是新的登录方式。请求签名、服务发现和登录，
正在由 [Web Bot Auth](https://datatracker.ietf.org/doc/html/draft-ietf-webbotauth-httpsig-protocol)、
[Poppy](https://personalagentprotocol.org/docs/1.0/spec)、[AAuth](https://openid.net/wg/aauth/) 和 OAuth 逐步确定。
Errandry 负责它们留空的部分：由人签名的授权、资源对每次操作必须做出的判定，以及回执。
它在设计上可以嵌入这些协议之中。[相关工作](docs/related-work.md)中有对比，也写明了别人领先的地方。

## 现状与路线

| | |
|---|---|
| 现在（0.1） | 核心规范、本地绑定（文件、日历）、HTTP 绑定、测试用订票网站、110 个向量、两个实现 |
| 实验性 | 担保方规约：服务方只得知智能体背后有一位可问责的人，而不知道姓名 |
| 下一步 | 所有者密钥存入硬件，每次签名都需要指纹。为智能体宿主生成沙箱配置。邮件和消息规约。预编译的二进制文件。 |
| 之后 | 基于 HTTP Message Signatures 的绑定。Poppy 与 OAuth 适配器。经过多个智能体的授权。 |

## 文档

| 规范 | 指南 |
|---|---|
| [核心](spec/v0.1/core.md) | [保护等级](docs/protection-tiers.md) |
| [本地绑定](spec/v0.1/local-binding.md) | [设计依据](docs/design-rationale.md) |
| [HTTP 绑定](spec/v0.1/http-binding.md) | [相关工作](docs/related-work.md) |
| [担保方规约](spec/v0.1/sponsor-profile.md) | [一致性向量](conformance) |
| [威胁模型](spec/v0.1/threat-model.md) | [安全策略](SECURITY.md) |

规范和指南的正文为英文。

## 参与贡献

欢迎第三个实现、新的向量、其他智能体宿主的适配器，以及你自己运营的资源的规约。
请看 [CONTRIBUTING.md](CONTRIBUTING.md)。发现了弱点？请看 [SECURITY.md](SECURITY.md)。

名字来自 *errand*，差事。在韩语里是 심부름：替别人跑一趟，手里带着一张字条。

## 许可证

[Apache-2.0](LICENSE)
