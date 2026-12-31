// The logo of the program: a G around a fan with six blades, and the lettering.
// The lettering is drawn as paths, so it looks the same without any font. Where
// the drawing comes from is in docs/LOGO.md.

/** The logo. Without a name it is decoration that screen readers skip. The colours
 *  come from the theme. Made as wide as it is high, it shows only the symbol. */
export function Brand({ name }: { name?: string }) {
  return (
    <svg className="brand" viewBox="0 0 967 168" preserveAspectRatio="xMinYMid slice" {...(name ? { role: "img", "aria-label": name } : { "aria-hidden": true })}>
      <path className="own" transform="scale(.84)" d="M179.86 39.82 A100 100 0 1 0 192 139.19 V94 H129 v32 H161.75 A67 67 0 1 1 153.51 59.68 Z M125.42 149.9 A56 56 0 0 1 99.02 155.99 Q111.42 135.15 104.94 115.22 A16 16 0 0 0 113.11 109.18 Q124.69 133.98 125.42 149.9Z M83.25 153.44 A56 56 0 0 1 60.13 139.32 Q83.57 133.11 92.89 114.33 A16 16 0 0 0 102.94 115.73 Q101.91 141.96 83.25 153.44Z M50.19 125.6 A56 56 0 0 1 44.01 99.22 Q64.89 111.54 84.8 105 A16 16 0 0 0 90.87 113.14 Q71.46 130.82 50.19 125.6Z M48.15 78.84 A56 56 0 0 1 64.15 56.98 Q68.39 80.85 86.31 91.71 A16 16 0 0 0 84.08 101.62 Q58.03 98.39 48.15 78.84Z M82.32 46.86 A56 56 0 0 1 109.34 44.78 Q93.96 63.54 97.39 84.21 A16 16 0 0 0 88.41 88.97 Q73.91 67.08 82.32 46.86Z M128.84 52 A56 56 0 0 1 148 71.16 Q123.76 71.69 110.28 87.74 A16 16 0 0 0 100.84 84.02 Q108.01 58.77 128.84 52Z" />
      <g transform="translate(196 34)">
        <path d="M92 0H25Q1 0 1 25V75Q1 100 26 100H70Q94 100 94 75V39H48V60H67V73Q67 77 63 77H33Q29 77 29 73V27Q29 23 33 23H92Z"/>
        <path fillRule="evenodd" d="M104 0H172Q198 0 198 26V43Q198 68 172 68H132V100H104ZM132 23V45H166Q171 45 171 40V28Q171 23 166 23Z"/>
        <path d="M207 0H235V72Q235 77 240 77H269Q274 77 274 72V0H302V75Q302 100 277 100H232Q207 100 207 75Z"/>
        <path transform="translate(6 0)" d="M427 0H363Q339 0 339 24V37Q339 59 362 59H400Q405 59 405 64V72Q405 77 400 77H340L348 100H409Q433 100 433 76V62Q433 38 409 38H372Q367 38 367 33V28Q367 23 372 23H435Z"/>
        <g transform="translate(6 0)"><path fillRule="evenodd" d="M516 22H463Q441 22 441 44V78Q441 100 463 100H480Q487 100 491 95V124H516ZM491 44V78H471Q466 78 466 73V49Q466 44 471 44Z"/>
        <path d="M526 22H551V73Q551 78 556 78H570Q575 78 575 73V22H600V78Q600 100 578 100H548Q526 100 526 78Z"/>
        <path fillRule="evenodd" d="M613 22H660Q682 22 682 44V100H628Q608 100 608 80V71Q608 52 628 52H657V47Q657 43 653 43H613ZM657 68H637Q633 68 633 72V76Q633 80 637 80H657Z"/>
        <path fillRule="evenodd" d="M740 0H765V100H740V95Q736 100 729 100H712Q690 100 690 78V44Q690 22 712 22H729Q736 22 740 27ZM740 44H720Q715 44 715 49V73Q715 78 720 78H740Z"/></g>
        <path className="own" d="M310 74H336V100H310Z" />
      </g>
    </svg>
  );
}
