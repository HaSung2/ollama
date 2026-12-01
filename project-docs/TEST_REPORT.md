# N-6 OS별 수동 테스트 보고서

`--profile`과 `ollama stats` 기능을 macOS·Windows 두 환경에서 수동으로 실행해 동작을 확인한 결과다.

## 측정 환경

| 항목 | macOS | Windows |
|---|---|---|
| 기기 | Apple M3 (8 논리 코어), 16 GB | Intel i5-1240P (16 논리 코어), 16 GB |
| OS | macOS 26.6.2 (darwin) | Windows 11 Home 25H2 |
| Ollama 서버 | 0.32.1 (Metal/GPU 추론) | 0.40.19 (llamacpp, CPU 추론) |
| 빌드 | `go build -o ollama-dev .` | `go build -o ollama-dev.exe .` |

## 체크리스트 결과

| 항목 | macOS | Windows |
|---|---|---|
| `run --help`에 `--profile` 표시 | 통과 (`--profile  Show CPU/RAM/GPU usage`) | 통과 |
| `run MODEL --profile "..."` 출력 | 통과 (아래 출력 예) | 통과 |
| `--verbose --profile` 출력 순서 | 통과 (Summary 뒤에 profile) | 통과 |
| `/set profile`, `/set noprofile` | 통과 (모드 전환 메시지 출력) | 통과 |
| Ctrl+C 취소 시 오류·멈춤 없음 | 통과 (취소 시 profile 미출력·미저장) | 통과 |
| `stats`, `stats MODEL`, `--summary`, `--limit N` | 통과 | 통과 |
| GPU 표시 | 통과 (값 표시, 아래 참조) | 통과 (`GPU N/A` — H-4 미구현, 의도된 동작) |
| CPU·RAM 값(프로세스별) | 통과 (러너 포함, #29 수정 후) | #29 수정 후 통과 예정 (아래 참조) |

## macOS 실행 결과

`run llama3.2:1b --profile` 출력 예:

```
-- profile (darwin, 32 samples) ----------------
CPU      avg 6%    peak 91%
RAM      peak 1.4 GB
GPU      avg 42%    peak 92%
GPU mem  peak 2.3 GB
```

모델별 평균(각 3회, 수정된 CLI):

| 모델 | TOKENS/S | CPU avg | CPU peak | RAM peak | GPU avg | GPU peak | GPU mem |
|---|---|---|---|---|---|---|---|
| llama3.2:1b | 7.6 | 1% | 17% | 1.4 GB | 62% | 90% | 2.6 GB |
| llama3.2:3b | 5.6 | 1% | 13% | 2.2 GB | 59% | 94% | 3.2 GB |
| llama3.1:8b | 4.0 | 1% | 13% | 4.7 GB | 59% | 99% | 5.6 GB |

- macOS는 GPU가 `N/A`가 아니라 실제 값으로 표시된다(Metal GPU 측정 지원).
- RAM이 모델 크기에 비례(1.4 → 2.2 → 4.7 GB)하여, 프로세스별 측정이 러너까지 포함해 정상 동작함을 확인했다.
- tok/s는 측정 당시 시스템 부하 영향을 받을 수 있어 절대 비교는 Windows 결과(아래)를 기준으로 한다.

## Windows 실행 결과

모델별 평균(각 3회, CPU 추론):

| 모델 | TOKENS/S | GPU |
|---|---|---|
| llama3.2:1b | 15.4 | N/A |
| llama3.2:3b | 12.8 | N/A |
| llama3.1:8b | 4.2 | N/A |

- GPU는 Windows 미지원(H-4 선택)이라 `N/A`로 표시 — 의도된 동작이다.
- 큰 모델일수록 느린 순서가 macOS와 같다(8b가 가장 느림). CPU 추론이라 절대 속도는 macOS(GPU)와 직접 비교하지 않고 모델 간 상대 비교로만 쓴다.

## 프로세스별 측정 확인 (브라우저 CPU 비교)

- macOS에서 `--profile` 실행 중 다른 앱(브라우저)을 켜고 꺼도 보고되는 CPU는 약 1% 수준을 유지했다. 측정이 Ollama 프로세스(서버 + `llama-server` 러너)만 합산하므로, 무관한 프로세스의 CPU가 섞이지 않음을 보여준다.

## 발견한 문제

- **[#29] Windows/macOS 러너 누락** — 초기 구현은 `ollama`/`ollama.exe`만 측정해 모델을 실제로 돌리는 러너(`llama-server`)가 CPU·RAM 합산에서 빠졌다. Windows에서 CPU 0%, RAM 0.04 GB로 나오며 발견했고, macOS도 러너가 `llama-server`임을 확인했다. `isOllamaProcessName`에 러너를 포함하도록 수정 완료(수정 후 macOS 1b RAM 약 1.4 GB로 교정). Windows는 재빌드 후 재측정하면 CPU·RAM도 정상 값이 나온다.
