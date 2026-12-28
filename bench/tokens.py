"""Count source tokens per file and estimate text costs without calling a model."""
from pathlib import Path
import csv, hashlib, json, subprocess, argparse

ROOT = Path(__file__).resolve().parents[1]
def files(folder):
    return [str(p.relative_to(ROOT)) for p in sorted((ROOT/folder).glob("*.go")) if not p.name.endswith("_test.go")]

groups = {
    "shared": ["db/schema.sql","db/queries.json","web/index.html","web/style.css","web/app.js"],
    "ail": ["ailang/oncall.ail"],
    "py": ["python/app.py","web/config.json"],
    "ts": ["typescript/app.ts","web/config.json"],
    "ail_host": files("ailang/platform")+files("ailang/storage")+files("ailang/cmd/server"),
    "ail_engine":files("ailang/engine"),
    "py_host":["python/server.py"],
    "ts_host":["typescript/server.ts"],
    "guide":["docs/llm-guide.txt"],
}
def main():
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--input-price",type=float,default=.75)
    cli.add_argument("--output-price",type=float,default=4.50)
    cli.add_argument("--output",type=Path,default=ROOT/"artifacts/local")
    args=cli.parse_args()
    out=args.output
    out.mkdir(parents=True,exist_ok=True)
    names=sorted({p for members in groups.values() for p in members})
    data=[(ROOT/f).read_bytes() for f in names]
    texts=[b.decode("utf8") for b in data]
    counts=json.loads(subprocess.check_output(["node","bench/tokenize.mjs"],cwd=ROOT,input=json.dumps(texts).encode()))
    detail=[dict(path=f,sha256=hashlib.sha256(data[i]).hexdigest(),bytes=len(data[i]),**{k:v[i] for k,v in counts.items()}) for i,f in enumerate(names)]
    with (out/"tokens_by_file.csv").open("w",encoding="utf8",newline="") as f:
        writer=csv.DictWriter(f,fieldnames=list(detail[0]))
        writer.writeheader()
        writer.writerows(detail)
    totals={}
    for key in counts:
        by_file={r["path"]:r[key] for r in detail}
        sums={k:sum(by_file[p] for p in v) for k,v in groups.items()}
        totals[key]={}
        for lang in ["ail","py","ts"]:
            app=sums[lang]
            shared=sums["shared"]
            host=sums[lang+"_host"]
            engine=sums.get(lang+"_engine",0)
            full=app+shared
            totals[key][lang]=dict(app=app,shared=shared,product=full,host=host,engine=engine,
                with_host=full+host,all_sources=full+host+engine,extra_input=sums["guide"] if lang=="ail" else 0)
    cost={}
    for lang,scopes in totals["o200k_base"].items():
        cost[lang]={k:round(v*args.output_price/1e6,9) for k,v in scopes.items() if k!="extra_input"}
        cost[lang]["product_with_guide"]=round(cost[lang]["product"]+scopes["extra_input"]*args.input_price/1e6,9)
    report=dict(groups=groups,tokens=totals,usd=cost,usd_per_million=dict(input=args.input_price,output=args.output_price),
        reference="https://developers.openai.com/api/docs/models/gpt-5.4-mini",
        note="Totals sum the counts for individual UTF-8 files. Costs assume one generation pass with no reasoning tokens or retries. No API calls were made. For AILang only, product_with_guide includes the input cost of reading the guide once.")
    (out/"tokens.json").write_text(json.dumps(report,ensure_ascii=False,indent=2)+"\n",encoding="utf8")
    print(json.dumps({"o200k_base":totals["o200k_base"],"USD":cost},indent=2))
if __name__=="__main__":
    main()
