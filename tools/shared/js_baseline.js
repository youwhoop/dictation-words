// 三方一致性基准：函数体逐字复制自现有工程，作为「复用以上更新代码」的对照真值。
//   parseWordsFromText / voiceUrl  ← app/src/main/assets/index.html
//   sortOcrLines                  ← MainActivity.java sortOcrText 的规则移植（行容差 16px / 列容差 24px）
// 运行 `node js_baseline.js` 输出基准 JSON，供 tools/verify.py 比对 Rust / Go 实现。
'use strict';
const fs = require('fs');
const path = require('path');

function parseWordsFromText(text){const out=[],seen=new Set();text.split(/\r?\n/).forEach(line=>{const arr=line.match(/[A-Za-z][A-Za-z'\u2019-]*/g);if(!arr)return;const en=arr[0].replace(/\u2019/g,"'"),key=en.toLowerCase();if(seen.has(key))return;seen.add(key);const zh=(line.match(/[\u4e00-\u9fa5]+/g)||[]).join(' ');out.push({en,zh});});return out;}
function voiceUrl(en,acc){return 'https://dict.youdao.com/dictvoice?audio='+encodeURIComponent(en)+'&type='+(acc==='uk'?1:2);}

// 移植自 MainActivity.java sortOcrText(Text, order)
function sortOcrLines(entries, byColumn){
  return entries.map((e,i)=>({left:e.left,top:e.top,text:e.text,i}))
    .sort((a,b)=>{
      if(byColumn){const d=a.left-b.left;return Math.abs(d)>24?d:a.top-b.top;}
      const d=a.top-b.top;return Math.abs(d)>16?d:a.left-b.left;
    })
    .filter(e=>String(e.text).trim()!=='')
    .map(e=>String(e.text).trim());
}

function loadOcr(p){
  return fs.readFileSync(p,'utf8').split(/\r?\n/).filter(l=>l.trim()!=='').map(l=>{
    const [left,top,...rest]=l.split(',');
    return {left:parseInt(left,10),top:parseInt(top,10),text:rest.join(',')};
  });
}

if(require.main===module){
  const here=__dirname;
  const sample=fs.readFileSync(path.join(here,'fixtures/words_sample.txt'),'utf8');
  const ocr=loadOcr(path.join(here,'fixtures/ocr_lines.txt'));
  const words=parseWordsFromText(sample);
  const probes=[...words.map(w=>w.en),"can't","mother-in-law","don't","a b"];
  const out={
    parse: words,
    urls: {us:probes.map(w=>voiceUrl(w,'us')), uk:probes.map(w=>voiceUrl(w,'uk'))},
    probes: probes,
    row: sortOcrLines(ocr,false),
    col: sortOcrLines(ocr,true)
  };
  process.stdout.write(JSON.stringify(out));
}
module.exports={parseWordsFromText,voiceUrl,sortOcrLines,loadOcr};
