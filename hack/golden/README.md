# Upstream golden vectors

`gen.js` runs the upstream JavaScript logic and writes the expected outputs the Go port is
tested against:

| Output | Copied to | Checks |
| --- | --- | --- |
| `volumeid.json` | `internal/volumeid/testdata/upstream-golden.json` | `md5`, `crc8`, `crc16`, `crc32` id hash strategies (decimal strings, as `String(number)` in JS) |
| `tmpl.json` | `internal/tmpl/testdata/upstream-golden.json` | Handlebars rendering, including its HTML escaping of `& < > " ' \` =` |
| `expandenv.json` | `internal/config/testdata/expandenv-golden.json` | `${VAR}`/`$VAR` expansion and the `JSON.parse` coercion applied to every config string |

The files are committed; nobody needs Node to run the Go tests. To regenerate (only when the
upstream reference is refreshed):

```bash
mkdir -p /tmp/golden && cp hack/golden/gen.js /tmp/golden && cd /tmp/golden
npm init -y && npm install crc@4.3.2 handlebars@4.7.8
node gen.js   # then copy the three JSON files to the paths above
```

The npm versions above are the ones upstream's `package-lock.json` resolves at the pinned
commit (see `reference/README.md`); bump them only together with the reference.
