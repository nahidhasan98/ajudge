const known: Record<string, string> = {
  atcoder: 'AC', codechef: 'CC', codeforces: 'CF', hdu: 'HD', poj: 'PO', spoj: 'SP', uva: 'UV',
  lightoj: 'LO', toph: 'TP', kattis: 'KT', cses: 'CS', timus: 'TM', zoj: 'ZJ', uvalive: 'UL',
  hackerrank: 'HR', aizu: 'AZ', fzu: 'FZ', csu: 'CU', hysbz: 'HY', gym: 'GY', '51nod': '51',
}

export function judgeCode(oj: string): string {
  const ascii = oj.replace(/[^A-Za-z0-9]/g, '').slice(0, 2).toUpperCase()
  return known[oj.toLowerCase()] ?? (ascii || Array.from(oj)[0])
}

/** Neutral tile with a 2-letter mono code. No real judge branding. */
export function JudgeLogo({ oj, large }: { oj: string; large?: boolean }) {
  return (
    <span className={`jlogo ${large ? 'jlogo-lg' : ''}`} aria-hidden="true">
      {judgeCode(oj)}
    </span>
  )
}

export function JudgeChip({ oj }: { oj: string }) {
  return (
    <span className="jchip">
      <JudgeLogo oj={oj} />
      {oj}
    </span>
  )
}
