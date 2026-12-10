const crc = require("crc"); const crypto = require("crypto"); const Handlebars = require("handlebars");
const fs = require("fs");
const inputs = ["pvc-8f1b2c3d-4e5f-4a6b-9c7d-0e1f2a3b4c5d","pvc-00000000-0000-0000-0000-000000000000","a","default-data-postgres-0","ns-name-[1]","", "ünïcødé-volume"];
const ids = inputs.map(s => ({input: s, md5: crypto.createHash("md5").update(s).digest("hex"), crc8: String(crc.crc8(s)), crc16: String(crc.crc16(s)), crc32: String(crc.crc32(s))}));
fs.writeFileSync("volumeid.json", JSON.stringify({generator:"node "+process.version+", crc@4.3.2, node:crypto md5; volume_id = String(result)", vectors: ids}, null, 2)+"\n");
const params = {"csi.storage.k8s.io/pvc/name":"data-postgres-0","csi.storage.k8s.io/pvc/namespace":"db","weird":"a&b<c>\"d'e`f=g","fsType":"ext4"};
const tpls = [
 "{{ name }}",
 "{{ parameters.[csi.storage.k8s.io/pvc/namespace] }}-{{ parameters.[csi.storage.k8s.io/pvc/name] }}",
 "{{ parameters.weird }}",
 "{{{ parameters.weird }}}",
 "{{ parameters.missing }}",
 "pv-{{ name }}-{{ parameters.fsType }}",
 "{{#if parameters.fsType}}fs-{{ parameters.fsType }}{{else}}nofs{{/if}}",
];
const out = tpls.map(t => ({template: t, context: {name: "pvc-1234", parameters: params}, output: Handlebars.compile(t)({name: "pvc-1234", parameters: params})}));
fs.writeFileSync("tmpl.json", JSON.stringify({generator:"node "+process.version+", handlebars@4.7.8 Handlebars.compile(template)(context)", vectors: out}, null, 2)+"\n");
function expandenv(string, env) { return string.replace(/\$\{?[a-zA-Z_]+[a-zA-Z0-9_]*\}?/g, function (match) { match = match.replace(/[^A-Za-z0-9_]/g, ""); return env[match] || ""; }); }
const env = {HOST:"truenas.local", PORT:"443", APIKEY:"1-abc", FLAG:"true", JSONOBJ:'{"a":1}', EMPTY:""};
const strs = ["${HOST}","$HOST","https://${HOST}:${PORT}","${PORT}","${FLAG}","false","null","1e3","007","${JSONOBJ}","${UNSET}","pa$word","price: $5","${HOST","$HOST}","\"quoted\"","[1,2]","plain text","${EMPTY}","0x10"," 42 ",'{"port":"443"}','{"a":"true","b":["${PORT}","x"]}','{"o":"{\\"n\\":\\"1\\"}"}','{"h":"${HOST}","u":"${UNSET}"}'];
// traverse(options).forEach with this.update(v) and no stopHere (bin/democratic-csi): a node replaced by an object or array has its children visited too.
function coerceTree(v) { if (typeof v === "string") { v = expandenv(v, env); try { v = JSON.parse(v); } catch(e) {} } if (v !== null && typeof v === "object") { for (const k of Object.keys(v)) v[k] = coerceTree(v[k]); } return v; }
const exp = strs.map(s => { let v = expandenv(s, env); return {input: s, expanded: v, value: coerceTree(s)}; });
fs.writeFileSync("expandenv.json", JSON.stringify({generator:"upstream expandenv() from src/utils/general.js followed by JSON.parse fallback, as bin/democratic-csi applies to every string value of the config", env, vectors: exp}, null, 2)+"\n");
