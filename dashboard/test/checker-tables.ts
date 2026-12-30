export const mixed = [
  "round at 2026-12-29 16:02:06",
  "TARGET     STATUS  EXPECTED  RESULT       DURATION  ERROR",
  "billing    200     200       OK           3.104ms   ",
  "inventory  -       204       PENDING      0s        ",
  "orders     -       200       UNREACHABLE  1.207ms   Get \"http://orders.example:8081/health\": dial tcp: lookup orders.example: no such host",
  "payments   -       200       INVALID      412µs     parse \"http://pay ments\": invalid character \" \" in host name",
  "search     -       200       TIMEOUT      10.001s   Get \"http://search.example:8083/health?q=a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20a%20\": context deadline exceeded (Client.Timeout exceeded while awaiting headers)",
  "users      503     200       FAIL         5.021ms   ",
  "zebra      -       200       ERROR        1m1s      EOF",
  "7 targets, 1 ok, 6 not ok",
]

export const allOk = [
  "round at 2026-12-29 16:02:06",
  "TARGET   STATUS  EXPECTED  RESULT  DURATION  ERROR",
  "billing  200     200       OK      3ms       ",
  "users    204     204       OK      412µs     ",
  "2 targets, 2 ok, 0 not ok",
]

export const one = [
  "round at 2026-12-29 16:02:06",
  "TARGET  STATUS  EXPECTED  RESULT  DURATION  ERROR",
  "a       200     200       OK      1ms       ",
  "1 targets, 1 ok, 0 not ok",
]

export const none = [
  "round at 2026-12-29 16:02:06",
  "no results",
]

export const odd = [
  "round at 2026-12-29 16:02:06",
  "TARGET                        STATUS  EXPECTED  RESULT      DURATION  ERROR",
  "                              200     200       OK          1ms       ",
  "no results                    200     200       OK          1ms       ",
  "round at 2026-12-29 16:02:06  -       200       Outcome(9)  0s        ",
  "tab                           name    200       200         OK        1ms  ",
  "two  words 200  200  OK  3ms  500     200       FAIL        1ms       ",
  "שלום \u202eabc                     -       0         TIMEOUT     2m0s      <b>no</b>",
  "🐝 名前 <i>x</i>                 200     -1        OK          1ms       ",
  "7 targets, 4 ok, 3 not ok",
]
