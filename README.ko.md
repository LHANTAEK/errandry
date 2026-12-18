<h1 align="center">Errandry</h1>

<p align="center"><b>에이전트에게 열쇠 말고 심부름을 맡기세요.</b></p>

<p align="center">
AI 에이전트에게 내 권한의 일부만 떼어 맡기는 공개 규약과 작은 도구입니다.<br>
이 폴더만, 두 시간만, 5만 원 아래 표 한 장만. 내가 서명하고, 동작 하나하나마다 검사합니다.
</p>

<p align="center">
<a href="README.md">English</a> | <b>한국어</b> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.es.md">Español</a> | <a href="README.ja.md">日本語</a>
</p>

<p align="center">
<a href="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml"><img src="https://github.com/LHANTAEK/errandry/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
<img src="https://img.shields.io/badge/spec-0.1%20experimental-orange" alt="spec 0.1 experimental">
<img src="https://img.shields.io/badge/conformance-110%20vectors%2C%202%20implementations-brightgreen" alt="110 vectors, 2 implementations">
<a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
</p>

<p align="center"><img src="docs/assets/demo.gif" alt="대본대로 움직이는 에이전트가 허락받은 폴더만 읽고 나머지는 전부 거절당한 뒤, 주인이 서명한 한도 안에서 기차표를 정확히 한 장 삽니다" width="900"></p>

## 문제

비서에게 기차표 한 장을 사 달라고 합니다. 지금은 비서가 나로 로그인해야 그 일을 합니다. 그 순간부터
비서는 내 비밀번호로 되는 일을 전부, 원하는 만큼 오래 합니다. 서비스는 비서와 나를 구분하지 못합니다.

서비스들이 이 사실을 알아챘습니다. 2026년 미국 연방항소법원은 Amazon과 한 AI 회사의 소송을 두고 이렇게 적었습니다. 분쟁의 핵심은
"Perplexity가 'user-agent 문자열'을 쓰지 않기로 한 결정"이었다
([판결문](https://cdn.ca9.uscourts.gov/datastore/opinions/2026/08/04/26-1444.pdf)). 한 항공사는
운송약관을 고쳐 AI 에이전트를 금지했습니다. "승객이나 다른 사람이 그 행동을 감독하거나 승인하는지와
무관하게"라는 문구를 달았습니다
([보도](https://onemileatatime.com/news/united-airlines-bans-ai-agents-protect-customers/)).
한국에서는 몇 주 사이에 네이버, 쿠팡, 코레일, 무신사, 이동통신 3사가 비서 앱 하나를 막았습니다.
통신사는 이유를 밝혔습니다. "고객 본인 여부와 권한 위임 사실을 명확하게 확인하기 어렵다"
([보도](https://www.ddaily.co.kr/page/view/2026120411371998928)).

그래서 에이전트가 서비스에 들어가는 길은 둘뿐입니다. 나인 척하거나, 차단당합니다. 앞의 길은 나에게
위험하고 서비스는 누가 왔는지 모릅니다. 뒤의 길은 에이전트를 쓰는 이유를 버립니다.

빠진 조각은 사람들이 매일 하는 평범한 일입니다. **심부름 보내기.** 거기 가서, 이걸 하고, 이 돈
넘기지 말고, 여섯 시까지 돌아와. 책임질 사람이 써 준 쪽지를 들려 보내고, 가게 주인은 그 쪽지를
확인합니다.

## Errandry가 하는 일

**위임(grant).** 에이전트가 무엇을, 어디서, 얼마까지, 언제까지 해도 되는지 내가 서명합니다.
에이전트는 위임을 넓히지도, 늘리지도 못합니다.

**집행기(enforcer).** 자원을 지키는 쪽(내 맥의 폴더, 쇼핑몰의 내 계정)이 동작마다 위임과 대조합니다.
직접 계산한 사실과 직접 세는 카운터로 확인합니다. 모델에게 "이거 괜찮아?"라고 묻지 않습니다.

**영수증(receipt).** 집행기가 내 에이전트의 요청마다 내린 판정에 서명하고 사슬로 잇습니다. 내 에이전트가 무엇을 했고 무엇을
거절당했는지 나중에 확인합니다.

사람들이 이미 쓰는 에이전트와 함께 씁니다. 에이전트는 누구나 만들고, 어디에도 등록하지 않습니다.
에이전트의 키는 "같은 키가 다시 요청한다"는 사실만 증명합니다. 에이전트가 하는 모든 일의 근거는
위임입니다.

## 60초 만에 해 보기

계정도, API 키도, 모델도 필요 없습니다. macOS나 Linux에 [Go](https://go.dev/dl/) 1.25 이상만 준비합니다.

```sh
go run github.com/LHANTAEK/errandry/cmd/errandry@latest demo
```

위 영상이 내 컴퓨터에서 그대로 실행됩니다. 로컬 집행기와 127.0.0.1에 뜬 시험용 예매 서비스가 돕니다.
화면의 모든 결과는 둘이 실제로 내린 판정이고, 꾸민 장면은 없습니다.

## 내 에이전트에 붙이기

```sh
go install github.com/LHANTAEK/errandry/cmd/errandry@latest   # $(go env GOPATH)/bin 에 설치

errandry init                                      # 내 키와 빈 상태 생성
errandry install claude-code                       # codex, gemini, hermes, opencode, goose도 가능
claude mcp add --scope user errandry -- errandry mcp --agent claude-code
```

이제 에이전트는 Errandry 도구를 갖고, 위임은 하나도 없습니다. 심부름을 줍니다.

```sh
errandry allow claude-code read ~/Documents/meetings --for 2h
```

```text
claude-code may now, for 2h 0m:
  - list, read in ~/Documents/meetings; no dotfiles
grant g_KjOWbqgS   stop it with: errandry revoke g_KjOWbqgS
```

에이전트가 범위 밖으로 손을 뻗으면, 거절 메시지가 무엇이 필요한지 그대로 알려 줍니다.

```text
no_permission
The owner can allow it with: errandry allow claude-code read ~/Documents/private --for 2h
```

| 하고 싶은 일 | 입력 |
|---|---|
| 폴더에 새 파일을 만들게 하기 | `errandry allow claude-code write ~/notes` |
| 기존 파일 교체를 묻지 않고 5번까지 허용 | `errandry allow claude-code write ~/notes --overwrite 5` |
| `.ics` 파일 폴더에서 오늘 일정 읽기 | `errandry calendar-source ~/calendars` 다음 `errandry allow claude-code calendar today` |
| 대기 중인 교체·삭제 한 건 승인 | `errandry approve` |
| 에이전트마다 지금 가능한 일 보기 | `errandry status` |
| 지금 전부 멈추기 | `errandry revoke --all` |
| 지난 기록 보기 | `errandry log` |

위임은 따로 정하지 않으면 8시간 뒤 끝납니다. 점으로 시작하는 파일은 `--hidden`을 붙여야 포함됩니다.
쓰기 위임에서 새 파일 만들기는 바로 됩니다. 교체와 삭제는 나를 기다립니다. 에이전트는
`approval_required`를 받고, `errandry approve`가 바뀔 내용까지 포함해 그 동작을 그대로 보여 준 뒤
그 한 건에 대한 승인을 묻습니다.

> **의존하기 전에 꼭 읽어 주세요.** 평범한 노트북에서 내 계정으로 도는 프로그램은 Errandry를 거치지
> 않고도 내 파일에 닿고, Errandry의 키 파일도 읽습니다. 제한 없는 셸을 가진 에이전트가 그런
> 프로그램입니다. Errandry는 이 사실을 숨기지 않습니다. `errandry status`가 보호 등급을 보여 주고,
> 0.1에서 모든 로컬 경로의 등급은 GUARDED까지입니다. [보호 등급](docs/protection-tiers.md) 문서를 보세요.

## 동작 원리

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architecture-dark.svg">
  <img src="docs/assets/architecture-light.svg" alt="주인이 위임에 서명하고, 에이전트가 요청마다 서명하고, 집행기가 판정한 뒤 영수증에 서명합니다. 핵심은 고정이고 바인딩과 프로필은 열어 두었습니다." width="900">
</picture>

질문 셋, 키 셋입니다. **무엇을 맡겼나?** 위임에 찍힌 주인의 서명이 답합니다. **누가 요청하나?**
요청마다 찍히는 에이전트의 서명이 답합니다. **지금 이 동작을 해도 되나?** 집행기가 판정하고, 그
판정을 영수증에 서명합니다.

"오늘 부산 가는 KTX 한 자리, 49,999원을 1원도 넘기지 마"라는 말은 위임 안에서 이런 권한이 됩니다.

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

왼쪽 항목은 에이전트가 주장하는 값이 아닙니다. 서비스가 자기가 발행했고 바꾸지 못하는 제안(offer)에서
**직접 계산한 사실**입니다. `tickets`와 `spend`는 서비스가 세는 카운터입니다. 구매 한 번, 합계
49,999원입니다. 그래서 한도를 적은 사람과 한도를 집행하는 서비스가 같은 뜻으로 읽습니다.

핵심은 일부러 작게 잡았습니다. 서명 객체 다섯 개와 열두 단계 판정 절차 하나입니다. 이 부분이 바닥이고,
움직이지 않습니다. 테스트에서 요청 열두 개가 표 한 장을 두고 동시에 달려들고 하나만 통과합니다. 폐기는
바로 다음 요청부터 적용됩니다. 같은 동작을 다시 보내면 두 번 사지 않고 기록된 결과를 돌려줍니다. 나머지는
천장이고, 열어 두었습니다. 새 자원은 새 프로필로, 새 전송 방식은 새 바인딩으로 붙이고, 둘 다 핵심을
바꾸지 않습니다.

## 서비스 운영자에게

사용자 계정 안에서 움직이는 에이전트는 평범한 요청에 헤더 하나를 더해 보냅니다. 비밀번호도 세션도
갖지 않습니다.

```http
POST /purchase HTTP/1.1
Errandry-Invocation: eyJhbGciOiJFUzI1NiIsImtpZCI6...

{"offer_id":"of_0001","seats":1}
```

사용자는 자기 계정에 공개키를 한 번 등록했습니다. 헤더는 바로 이 메서드, URL, 본문에 대한 에이전트의
서명이고, 그 키로 서명된 위임 아래에 놓입니다. 판정은 서비스가 내립니다. 어떤 에이전트든 어떤
이유로든 거절할 권리가 그대로 남고, 허용한 일의 서명된 기록이 남습니다.

- [`rail/`](rail): Go로 쓴 시험용 예매 서비스(메모리 저장, 로그인은 대역)와 시나리오 테스트
- [`verifier-node/`](verifier-node): 같은 판정 엔진의 Node 구현, 외부 의존성 없음
- [HTTP 바인딩](spec/v0.1/http-binding.md): 규격

## 하지 않는 일

- **프롬프트 주입을 막지 않습니다.** 탈취된 에이전트도 위임이 허락한 일은 그대로 합니다. Errandry는
  피해 범위를 묶고 증거를 남깁니다.
- **동작의 조합을 판단하지 않습니다.** 비공개 파일 읽기와 허용된 메시지 보내기는 각각 허용된 동작
  둘입니다.
- **돌아가는 길은 지키지 못합니다.** 이미 로그인된 브라우저, 제한 없는 셸이 그렇습니다. Errandry는
  경로마다 이 사실을 알려 줍니다.
- **내가 누구인지 증명하지 않고, 누구 책임인지 정하지 않습니다.**
- **외부 감사를 받지 않았습니다.** 0.1은 실험 단계입니다. 돈이나 운영 데이터 앞에 두지 마세요.

[위협 모델](spec/v0.1/threat-model.md)에 보장하는 항목, 목표가 아닌 항목, 알려진 빈틈을 전부 적었습니다.

## 규격을 믿어도 되는 이유

기준 엔진(Go)과 검증기(JavaScript)는 서로 다른 작성자가 썼습니다. 두 번째 작성자는 규격 문서만 보고
작업했고, 첫 번째 구현의 코드를 읽지 못하게 했습니다. 두 구현이 같은 [벡터 110개](conformance)를
통과하고, 벡터의 기대 결과는 손으로 적었습니다. 적대적 리뷰와 두 번째 구현 과정에서 규격과 기준 엔진에 걸쳐
지적 23건이 나왔고 0.1 전에 모두 고쳤습니다. 그중 하나는 기준 엔진에 실제로 뚫린 구멍이었고, 기준
엔진의 자체 테스트는 그 구멍을 놓쳤습니다. 과정은 [설계 근거](docs/design-rationale.md)에 적었습니다.

두 구현 모두 외부 의존성이 없습니다.

## 다른 표준과의 관계

Errandry는 또 하나의 에이전트 신원 체계도, 새 로그인 방식도 아닙니다. 요청 서명, 서비스 발견, 로그인은
[Web Bot Auth](https://datatracker.ietf.org/doc/html/draft-ietf-webbotauth-httpsig-protocol),
[Poppy](https://personalagentprotocol.org/docs/1.0/spec), [AAuth](https://openid.net/wg/aauth/),
OAuth가 정리하는 중입니다. Errandry는 그 표준들이 비워 둔 부분을 맡습니다. 사람이 서명하는 위임,
자원이 동작마다 내려야 하는 판정, 영수증입니다. 그 표준들 안에 실리도록 썼습니다.
[관련 작업](docs/related-work.md)에 비교를 실었고, 다른 쪽이 앞선 지점도 적었습니다.

## 현재 상태와 계획

| | |
|---|---|
| 지금 (0.1) | 핵심 규격, 로컬 바인딩(파일, 캘린더), HTTP 바인딩, 시험용 예매 사이트, 벡터 110개, 구현 둘 |
| 실험 | 스폰서 프로필: 서비스는 책임질 사람이 에이전트 뒤에 존재한다는 사실만 알고, 이름은 모릅니다 |
| 다음 | 서명마다 지문을 요구하는 하드웨어 보관 주인 키. 에이전트 호스트용 샌드박스 설정 생성. 메일·메신저 프로필. 빌드된 바이너리 배포. |
| 그 뒤 | HTTP Message Signatures 바인딩. Poppy와 OAuth 어댑터. 여러 에이전트를 거치는 위임. |

## 문서

| 규격 | 안내 |
|---|---|
| [핵심](spec/v0.1/core.md) | [보호 등급](docs/protection-tiers.md) |
| [로컬 바인딩](spec/v0.1/local-binding.md) | [설계 근거](docs/design-rationale.md) |
| [HTTP 바인딩](spec/v0.1/http-binding.md) | [관련 작업](docs/related-work.md) |
| [스폰서 프로필](spec/v0.1/sponsor-profile.md) | [적합성 벡터](conformance) |
| [위협 모델](spec/v0.1/threat-model.md) | [보안 정책](SECURITY.md) |

규격과 안내 문서의 본문은 영어입니다.

## 기여

세 번째 구현, 새 벡터, 다른 에이전트 호스트용 어댑터, 직접 운영하는 자원의 프로필을 환영합니다.
[CONTRIBUTING.md](CONTRIBUTING.md)를 보세요. 약점을 찾았다면 [SECURITY.md](SECURITY.md)를 보세요.

이름은 *errand*, 심부름에서 왔습니다. 누군가를 대신해, 쪽지 한 장 들고 다녀오는 작은 일입니다.

## 라이선스

[Apache-2.0](LICENSE)
