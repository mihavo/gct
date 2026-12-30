import type { Table } from "./rounds-model"

export const strangeTables: Record<string, Table> = {
  "wide and combining names": {
    result: "1 of 4 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET    STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "e\u0301\u0301\u0301cole  200     200       OK           3ms       ",
      "検査対象      200     200       OK           3ms       ",
      "한국어 서비스   200     200       OK           3ms       ",
      "ｆｕｌｌ      -       200       UNREACHABLE  1.207ms   ",
      "4 targets, 3 ok, 1 not ok",
    ],
  },
  "emoji names": {
    result: "1 of 4 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET            STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "𝒶𝒷𝒸𝒹𝑒𝒻𝑔           -       200       UNREACHABLE  1.207ms   🐝 stung",
      "🇬🇷🇬🇷🇬🇷🇬🇷🇬🇷🇬🇷🇬🇷🇬🇷  200     200       OK           3ms       ",
      "👍🏽                200     200       OK           3ms       ",
      "👨\u200d👩\u200d👧\u200d👦           200     200       OK           3ms       ",
      "4 targets, 3 ok, 1 not ok",
    ],
  },
  "names in other directions": {
    result: "1 of 5 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET     STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "שלום עולם  200     200       OK           3ms       ",
      "مرحبا      200     200       OK           3ms       ",
      "\u200b          -       200       UNREACHABLE  1.207ms   שגיאה \u202e",
      "\u202eabc\u202c      200     200       OK           3ms       ",
      "\u2066x         200     200       OK           3ms       ",
      "5 targets, 4 ok, 1 not ok",
    ],
  },
  "names with runs of spaces": {
    result: "1 of 4 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET                  STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "                        200     200       OK           3ms       ",
      "                        200     200       OK           3ms       ",
      "  a  b    c             200     200       OK           3ms       ",
      "x                    y  -       200       UNREACHABLE  1.207ms   a  b   c      d",
      "4 targets, 3 ok, 1 not ok",
    ],
  },
  "names like a header": {
    result: "1 of 3 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET                                             STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "ERROR                                              -       200       UNREACHABLE  1.207ms   TARGET  STATUS  EXPECTED  RESULT  DURATION  ERROR",
      "TARGET                                             200     200       OK           3ms       ",
      "TARGET  STATUS  EXPECTED  RESULT  DURATION  ERROR  200     200       OK           3ms       ",
      "3 targets, 2 ok, 1 not ok",
    ],
  },
  "names like a summary": {
    result: "1 of 2 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET                     STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "1 targets, 1 ok, 0 not ok  200     200       OK           3ms       ",
      "3 targets, 0 ok, 3 not ok  -       200       UNREACHABLE  1.207ms   2 targets, 2 ok, 0 not ok",
      "2 targets, 1 ok, 1 not ok",
    ],
  },
  "names like no results": {
    result: "1 of 2 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET        STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "no results    200     200       OK           3ms       ",
      "no results    -       200       UNREACHABLE  1.207ms   no results",
      "2 targets, 1 ok, 1 not ok",
    ],
  },
  "names like the start of a round": {
    result: "1 of 2 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET                        STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "round at                      -       200       UNREACHABLE  1.207ms   round at 2026-12-29 16:02:06",
      "round at 2026-12-29 16:02:06  200     200       OK           3ms       ",
      "2 targets, 1 ok, 1 not ok",
    ],
  },
  "names like a log line": {
    result: "1 of 2 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET                           STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "2026/12/29 16:02:06 ERROR m a=1  200     200       OK           3ms       ",
      "a=1                              -       200       UNREACHABLE  1.207ms   2026/12/29 16:02:06 WARN m k=\"v\"",
      "2 targets, 1 ok, 1 not ok",
    ],
  },
  "names with tabs": {
    result: "1 of 4 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET  STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "                200       200          OK        3ms  ",
      "a       b       200       200          OK        3ms  ",
      "c       d       e         f            g         h    200  200  OK  3ms  ",
      "plain   -       200       UNREACHABLE  1.207ms   ",
      "4 targets, 3 ok, 1 not ok",
    ],
  },
  "other invisible characters": {
    result: "1 of 5 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET   STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "a\u00a0b      200     200       OK           3ms       ",
      "a\u2028b\u2029c\u0085d  200     200       OK           3ms       ",
      "z\u00a0       -       200       UNREACHABLE  1.207ms   e\u2028f\u00a0\u00a0",
      "\u00a0\u00a0       200     200       OK           3ms       ",
      "\ufeffx       200     200       OK           3ms       ",
      "5 targets, 4 ok, 1 not ok",
    ],
  },
  "errors with tabs and runs of spaces": {
    result: "6 of 6 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET  STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "a       -       200       UNREACHABLE  1.207ms   ",
      "b       -       200       UNREACHABLE  1.207ms   ",
      "c       -       200       UNREACHABLE  1.207ms      ",
      "d       -       200       UNREACHABLE  1.207ms   x  y    z",
      "e       -       200       UNREACHABLE  1.207ms     x    y  ",
      "f       -       200       UNREACHABLE  1.207ms   a\rb",
      "6 targets, 0 ok, 6 not ok",
    ],
  },
  "numbers and times of every width": {
    result: "1 of 3 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET    STATUS  EXPECTED  RESULT  DURATION               ERROR",
      "negative  -1      -200      FAIL    1.207ms                ",
      "slow      200     200       OK      2562047h47m16.854775s  ",
      "zero      200     200       OK      0s                     ",
      "3 targets, 2 ok, 1 not ok",
    ],
  },
  "only targets that aren't ok": {
    result: "2 of 2 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET  STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "a       -       200       UNREACHABLE  1.207ms   EOF",
      "b       -       200       UNREACHABLE  1.207ms   EOF",
      "2 targets, 0 ok, 2 not ok",
    ],
  },
  "a single target that isn't ok": {
    result: "1 of 1 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET  STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "a       -       200       UNREACHABLE  1.207ms   EOF",
      "1 targets, 0 ok, 1 not ok",
    ],
  },
  "the same name twice": {
    result: "1 of 2 not ok",
    lines: [
      "round at 2026-12-29 16:02:06",
      "TARGET  STATUS  EXPECTED  RESULT       DURATION  ERROR",
      "a       200     200       OK           3ms       ",
      "a       -       200       UNREACHABLE  1.207ms   EOF",
      "2 targets, 1 ok, 1 not ok",
    ],
  },
}
