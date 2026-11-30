# N-7 모델 비교 측정 결과

`--profile`과 `ollama stats`로 크기가 다른 세 모델을 같은 조건에서 측정해, 모델 크기가 하드웨어 사용량에 어떻게 반영되는지 비교한다.

> 상태: GPU 메모리(3절)는 macOS 측정으로 확정, 처리량(5절)은 Windows 기기에서 재측정해 반영했다. Windows에서 CPU·RAM 측정이 러너 프로세스를 놓치는 문제를 발견해 별도 버그로 등록했고, #29에서 수정해 4절을 교정했다(7절).

## 1. 측정 환경

### macOS (GPU 메모리, CPU 관찰)

| 항목 | 값 |
|---|---|
| 기기 | Apple M3 (8 논리 코어) |
| 메모리 | 16 GB (통합 메모리) |
| OS | macOS 26.6.2 (darwin) |
| Ollama | 0.32.1 |
| 측정 간격 | 0.2초 (기본값) |

### Windows (처리량 재측정, OS별 동작)

| 항목 | 값 |
|---|---|
| 기기 | Samsung 노트북 (모델 930QED) |
| CPU | Intel Core i5-1240P (12코어 / 16 논리 코어) |
| 메모리 | 16 GB (사용 가능 15.6 GB) |
| GPU | Intel Iris Xe (내장). Ollama는 이 GPU를 쓰지 않으며 `ollama ps` 기준 **100% CPU**로 추론 |
| OS | Windows 11 Home 25H2 (빌드 26200.9974) |
| Ollama | 0.40.19 (러너: llamacpp) |
| 측정 일시 | 2026-11-30 15:23~15:27 |

## 2. 측정 방법

- 대상 모델: `llama3.2:1b`, `llama3.2:3b`, `llama3.1:8b`
- 각 모델에 동일한 프롬프트 3개를 `--profile`로 실행하고, 결과는 `~/.ollama/stats.jsonl`에 자동 저장된다.
- 집계는 `ollama stats --summary`(모델별 평균)로 뽑았다.
- Windows 재측정은 `tools/profile-bench/bench.py`로 진행했다. 모델마다 워밍업 1회(모델 로드 포함, 결과에서 제외) 후 프롬프트 3개를 1회씩 실행하고, 실행 사이 10초 대기, 모델이 끝나면 `stop`으로 내렸다. 측정 중 브라우저 등 무거운 앱은 닫았다.
- 프롬프트(각 "두 문장으로" 요청): 하늘이 파란 이유 / 물이 끓는 원리 / 컴퓨터가 0·1만 쓰는 이유

재현:
```bash
for p in "하늘은 왜 파란지 두 문장으로 설명해줘" "물이 끓는 원리를 두 문장으로 설명해줘" "컴퓨터가 0과 1만 쓰는 이유를 두 문장으로 설명해줘"; do
  for m in llama3.2:1b llama3.2:3b llama3.1:8b; do
    ollama run "$m" --profile "$p"
  done
done
ollama stats --summary
```

## 3. 결과 ① GPU 메모리 — 모델 크기에 비례 (확정)

모델별 평균(각 3회):

| 모델 | 모델 파일 크기 | GPU 메모리(peak 평균) |
|---|---|---|
| llama3.2:1b | 1.3 GB | **3.8 GB** |
| llama3.2:3b | 2.0 GB | **4.6 GB** |
| llama3.1:8b | 4.9 GB | **7.1 GB** |

- **모델이 클수록 GPU 메모리를 더 쓴다** — 1b → 3b → 8b로 단조 증가(3.8 → 4.6 → 7.1 GB).
- macOS는 프로세스별 GPU 분리가 불가능해 이 값은 **시스템 전체 GPU 메모리**다. 따라서 윈도 서버 등 공통 기반 사용량이 포함된 절대치이며, **모델 간 증가분**(1b→3b +0.8 GB, 3b→8b +2.5 GB)이 모델 자체의 메모리 부담을 더 잘 보여준다. 증가 추세는 모델 파일 크기와 일치한다.
- 이 결과는 CPU 부하·측정 환경과 무관하므로 신뢰할 수 있다.

## 4. 결과 ② CPU·RAM — 러너 포함으로 교정

> 초기 측정은 모델을 실제로 돌리는 **러너 프로세스(`llama-server`)를 빠뜨려** RAM이 서버 프로세스(약 50 MB)만 잡혔다. 7절에서 Windows 측정 중 발견됐고, macOS도 동일함을 확인해 #29로 수정했다. 아래는 수정 후 기준이다.

- macOS 러너도 `llama-server`다(`.../lib/ollama/llama-server`). `isOllamaProcessName`이 `ollama`만 매칭해 러너가 빠졌던 것을, #29에서 `llama-server`까지 포함하도록 고쳤다(실행 경로에 `ollama`가 있는지로 오탐 방지).
macOS에서 수정된 CLI로 재측정한 모델별 평균(각 3회):

| 모델 | RAM peak | CPU avg | CPU peak |
|---|---|---|---|
| llama3.2:1b | **1.4 GB** | 1% | 17% |
| llama3.2:3b | **2.2 GB** | 1% | 13% |
| llama3.1:8b | **4.7 GB** | 1% | 13% |

- macOS 러너도 `llama-server`다(`.../lib/ollama/llama-server`). `isOllamaProcessName`이 `ollama`만 매칭해 러너가 빠졌던 것을, #29에서 `llama-server`까지 포함하도록 고쳤다(실행 경로에 `ollama`가 있는지로 오탐 방지).
- **RAM — 모델 크기에 비례**: 러너를 포함하니 RAM이 로드된 모델 크기를 반영한다(1.4 → 2.2 → 4.7 GB). 수정 전에는 서버 프로세스만 잡혀 세 모델 모두 약 0.05 GB로 나왔다. 값은 모델 파일 크기(1.3 / 2.0 / 4.9 GB)와 같은 추세다.
- **CPU — 낮게 유지(Metal)**: 러너를 포함해도 프로세스 CPU 평균은 약 1%다. Apple Silicon에서는 추론이 **Metal(GPU)** 에서 수행되므로 실제 연산 부하는 GPU 사용률(3절, 70~100%)로 나타나고, 프로세스 CPU는 토큰 디코딩·입출력 수준에 그친다. peak(11~20%)는 모델 로드·디코딩 순간의 짧은 스파이크다.
- 즉 "CPU/RAM은 Ollama 프로세스(서버+러너)만, GPU는 시스템 전체" 설계가 수정 후 의도대로 동작한다.

## 5. 결과 ③ 처리량(tok/s) — Windows 재측정

Windows(i5-1240P, CPU 추론) 실측, 모델별 3회:

| 모델 | TOKENS/S 평균 | 회차별 (프롬프트 1 / 2 / 3) | 참고: macOS 측정(메모리 포화) |
|---|---|---|---|
| llama3.2:1b | **15.4** | 12.5 / 14.2 / 19.4 | 1.8 |
| llama3.2:3b | **12.8** | 13.8 / 12.5 / 12.2 | 1.7 |
| llama3.1:8b | **4.2** | 4.2 / 4.2 / 4.3 | 1.0 |

- **큰 모델일수록 느리다.** 8b는 1b의 약 1/4 속도로, 모델 크기(1.3 → 2.0 → 4.9 GB)와 같은 방향이다. macOS에서 본 상대 순서가 정상 환경에서도 유지된다.
- **절대값은 macOS 측정보다 약 4~9배 높다.** macOS 측정이 메모리 포화로 왜곡되었다는 해석(6절)을 뒷받침한다.
- 1b와 3b의 차이(15.4 대 12.8)가 크기 차이에 비해 작다. CPU 추론에서는 작은 모델일수록 토큰당 계산 외의 고정 비용 비중이 커지기 때문으로 보이며, 1b는 회차별 편차(12.5~19.4)도 크다. 8b는 세 회차가 거의 같아 가장 안정적이다.
- tok/s는 CLI가 아니라 Ollama 서버가 보고한 `eval_count / eval_duration`이므로 7절의 CPU·RAM 측정 문제와 무관하다.
- 원본 기록: Windows `%USERPROFILE%\.ollama\stats.jsonl` (9줄, 2026-11-30 15:23~15:27)

## 6. 측정 한계와 후속 작업

- **메모리 제약**: 16 GB 기기에서 다른 앱과 동시 실행 시 스왑이 포화되어 처리량 측정이 왜곡된다. 특히 8b(4.9 GB)는 여유가 거의 없다.
- **후속**:
  1. 메모리를 비운 상태(불필요한 앱 종료, 가능하면 재부팅으로 스왑 초기화)에서 처리량 재측정
  2. RAM이 더 큰 팀원 기기에서 교차 측정 → [N-6] OS별 수동 테스트와 겸해 수행
- GPU 메모리 비교(3절)는 재측정 없이 그대로 사용 가능하다.
- 위 후속 2번(다른 기기 교차 측정)은 Windows 기기로 진행했다(5절). Windows는 CPU 추론이라 macOS(GPU 추론)와 절대 속도를 직접 비교할 수는 없고, 모델 간 상대 비교로만 쓴다.
- 각 모델·프롬프트 조합을 1회씩만 실행했다. 더 정확한 비교에는 `bench.py --repeat 3` 이상을 권장한다.

## 7. OS별 동작 (N-6 겸)

Windows 실행 결과를 TEAM_GUIDE 8.4 N-6 체크리스트 기준으로 정리했다.

| 항목 | Windows 결과 |
|---|---|
| `run --help`에 `--profile` 표시 | 통과 (`--profile   Show CPU/RAM/GPU usage`) |
| `run MODEL --profile "프롬프트"` | 통과. 응답 아래에 프로파일 표 출력 |
| `--verbose --profile` 출력 순서 | 통과. verbose 통계(eval rate 등) 다음에 프로파일 표 |
| `stats`, `stats MODEL`, `stats --summary`, `stats --limit 3` | 통과. 기록 9건, 모델 필터(`llama3.2` → 1b·3b), limit, 요약 표 모두 정상 |
| GPU 표시 | 통과. `GPU N/A`, `GPU mem N/A` (Windows GPU 측정은 선택 작업 H-4로 미구현, 의도된 동작) |
| CPU·RAM 값 | **실패.** 모든 실행에서 CPU 평균 0%, RAM peak 약 0.04 GB(45 MB) |
| `/set profile`, Ctrl+C 취소, 브라우저 켜고 끈 CPU 비교 | 미실시(수동 확인 필요) |

**CPU·RAM 실패 원인.** 추론이 CPU에서 돌고(`ollama ps`: 100% CPU) 모델이 메모리에 1.5~2.6 GB 올라가 있는데도 측정값이 0%, 45 MB로 나왔다. 실행 중 프로세스 목록을 확인한 결과, Ollama 0.40의 Windows 러너는 `ollama.exe`가 아니라 **`llama-server.exe`**(`%LOCALAPPDATA%\Programs\Ollama\lib\ollama\llama-server.exe`)로 실행된다.

| 프로세스 | 메모리 | 측정 포함 여부 |
|---|---|---|
| `llama-server.exe` (llama3.2:3b 러너) | 2,449 MB | 제외됨 |
| `llama-server.exe` (llama3.2:1b 러너) | 1,460 MB | 제외됨 |
| `ollama.exe` (서버) | 약 45 MB | 포함 |

CPU·RAM 측정(H-3)은 이름이 정확히 `ollama` 또는 `ollama.exe`인 프로세스만 합산하므로, 실제로 모델을 돌리는 러너가 빠지고 서버 프로세스만 잡혔다. 따라서 **Windows의 CPU·RAM 수치는 이 문서에서 사용하지 않는다.** 버그 이슈로 등록해 담당자(H-3)에게 전달했다.

> 확인 완료: macOS 러너도 `llama-server`로 실행되어(서버 약 47 MB + 러너 약 1369 MB) 동일하게 빠져 있었다. #29에서 `isOllamaProcessName`에 러너를 포함하도록 수정했고, 수정 후 1b 측정값이 약 1.4 GB로 교정됐다(4절 반영).

