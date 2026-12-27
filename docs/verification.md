# Verification

Local checks on Windows amd64 using Go 1.27.5 passed formatting, `go vet ./...`, `go test ./...` and production builds for Windows amd64 and Linux amd64. Tests use original lyric fixtures and local HTTP mocks.

## Synthetic benchmarks

Measured on an AMD Ryzen 5 PRO 2500U with `go test -bench . -benchmem -benchtime=200ms`.

| Benchmark | Time | Allocations |
| --- | --- | --- |
| Guild state lookup and position | 102.6 ns/op | 4 B/op, 1 alloc/op |
| Small TTML parse | 13.2 µs/op | 3,144 B/op, 82 allocs/op |
| Active line lookup among 500 lines | 18.46 ns/op | 0 B/op, 0 allocs/op |

The synthetic 100-guild, 20-queued-track state benchmark reported approximately 793 KB of Go heap including the test process. Fixture strings are shared and this figure excludes network connections, operating-system memory and real track metadata. It is not a production RSS measurement. The 70 MB runtime target remains unverified on Pella.

The local race run could not compile because GCC was unavailable. GitHub Actions is configured to run the race detector and PostgreSQL integration tests with a disposable database. Local PostgreSQL integration was skipped without `NIMOLYRICS_TEST_DATABASE_URL`.

Live Discord playback, voice recovery, external provider responses and Pella resource usage require deployment credentials and an authorized node. These end-to-end checks remain outstanding.
