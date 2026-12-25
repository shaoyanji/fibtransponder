# Bagua annotation for FSVM events

This is annotation for ordered logs, not a semantic claim and not a change to
the FSVM. Canonical tag form:

`[bagua:<trigram>:<bits>:<code>:<meaning>:<act>]`

| FSVM event | Trigram | Tag |
| --- | --- | --- |
| DILATE (adjacent `11`) | ☳ zhen | `[bagua:zhen:100:4:policy-boundary:act]` |
| MARKER (zero-run threshold) | ☲ li | `[bagua:li:101:5:evidenced-policy:ground]` |
| stream end (out-of-band only) | ☷ kun | `[bagua:kun:000:0:ungrounded-prose:eof]` |

`kun` is transport-only and never a claim. Grep these tags with
[`bagua-grep`](https://github.com/shaoyanji/bagua-grep) or `rg '\[bagua:li:'`.
