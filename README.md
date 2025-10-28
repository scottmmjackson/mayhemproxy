# Mayhem Proxy

Mayhem Proxy is a proxy server that simulates real-world network conditions.

## Installation



## Usage

```
$ mayhemproxy -h
Usage of mayhemproxy:
  -error-rate float
        Random error rate (0.0-1.0) (default 0.05)
  -max-delay int
        Maximum delay in milliseconds (default 500)
  -max-outage int
        Maximum outage duration in seconds (default 30)
  -min-delay int
        Minimum delay in milliseconds (default 10)
  -min-outage int
        Minimum outage duration in seconds (default 5)
  -outage-rate float
        Outage probability per minute (0.0-1.0) (default 0.1)
  -patterns string
        Comma-separated regex patterns to match paths (empty = match all)
  -port int
        Proxy port (default 8080)
  -target string
        Target server URL (default "http://localhost:3000")
```