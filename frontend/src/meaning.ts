const labels: Record<string, string> = {
  n: '名词', v: '动词', vt: '及物动词', vi: '不及物动词', aux: '助动词',
  adj: '形容词', a: '形容词', adv: '副词', ad: '副词', pron: '代词',
  prep: '介词', conj: '连词', num: '数词', art: '冠词', int: '感叹词',
  interj: '感叹词', abbr: '缩写', pref: '前缀', suf: '后缀',
}

// 新词库使用「n. …；vt. …」。旧数据中词性可能紧接中文，联合词性共用一组释义。
const tag = `(?:${Object.keys(labels).join('|')})\\.`
const marker = new RegExp(`\\b(${tag}(?:\\s*&\\s*${tag})*)`, 'i')

export function parseMeaning(meaning?: string) {
  const parts = (meaning ?? '').split(marker)
  const senses = []
  for (let i = 0; i < parts.length; i += 2) {
    const text = parts[i].trim().replace(/[；;]$/, '').trimEnd()
    if (!text) continue
    const tags = i ? parts[i - 1].toLowerCase().split(/\s*&\s*/) : []
    const pos = tags.join(' & ')
    const title = tags.map(t => labels[t.slice(0, -1)]).join('、')
    senses.push({ pos, title, text })
  }
  return senses
}
