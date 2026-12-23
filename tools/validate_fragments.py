import json
import os
import sys
import jsonschema

schema = json.load(open(sys.argv[1]))
frag_dir = sys.argv[2]
defs = schema["$defs"]
root = {"$defs": defs}

def validator(ref):
    return jsonschema.Draft7Validator({"$ref": ref, "$defs": defs})

prof_v = validator("#/$defs/Profile")
scheme_item = defs["SchemeList"]["items"]
scheme_v = jsonschema.Draft7Validator({"$defs": defs, **scheme_item})

bad = 0
files = sorted(f for f in os.listdir(frag_dir) if f.endswith(".json"))
for f in files:
    d = json.load(open(os.path.join(frag_dir, f)))
    errs = []
    for p in d["profiles"]:
        errs += [("profile", e.message, list(e.path)) for e in prof_v.iter_errors(p)]
        unknown = [k for k in p if k not in defs["Profile"]["properties"]]
        errs += [("profile", "unknown key " + k, []) for k in unknown]
        fk = [k for k in p.get("font", {}) if k not in defs["FontConfig"]["properties"]]
        errs += [("font", "unknown key " + k, []) for k in fk]
    for s in d["schemes"]:
        errs += [("scheme", e.message, list(e.path)) for e in scheme_v.iter_errors(s)]
        unknown = [k for k in s if k not in scheme_item["properties"]]
        errs += [("scheme", "unknown key " + k, []) for k in unknown]
        missing = [k for k in ("black","red","green","yellow","blue","purple","cyan","white","brightBlack","brightRed","brightGreen","brightYellow","brightBlue","brightPurple","brightCyan","brightWhite","name") if k not in s]
        errs += [("scheme", "missing " + k, []) for k in missing]
    ref = d["profiles"][0]["colorScheme"]
    if ref not in [s["name"] for s in d["schemes"]]:
        errs.append(("link", "profile colorScheme not defined in fragment", []))
    if errs:
        bad += 1
        print("FAIL", f)
        for e in errs[:6]:
            print("   ", e)
print(f"checked {len(files)} fragments, {bad} with problems")
sys.exit(1 if bad else 0)
