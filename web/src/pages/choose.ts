// Which model answers in a conversation. One that runs elsewhere is only taken
// when the person has chosen it, never because another one is missing.
import type { Choice, TeamChoice } from "./Team";

export const elsewhere = (id: string) => /^(source|chatgpt):/.test(id);

/** The model for the next question, "" when the person has to choose.
 * wanted was chosen just now, before was used last in this conversation. */
export function choose(wanted: string, before: string, choices: Choice[]): string {
  const there = (id: string) => choices.some((c) => c.id === id);
  if (wanted) {
    if (there(wanted)) return wanted;
    // From the overview only the account is known, then its first model is taken.
    const ofAccount = choices.find((c) => c.id.startsWith(`${wanted}:`));
    if (ofAccount) return ofAccount.id;
  } else if (there(before)) return before;
  return choices.find((c) => !elsewhere(c.id))?.id ?? "";
}

/** The team as far as its models are there. Without an earlier choice only
 * models of this computer are proposed, and nobody becomes the lead unasked
 * who runs elsewhere. */
export function chooseTeam(wanted: TeamChoice | undefined, choices: Choice[]): TeamChoice {
  const there = (id: string) => choices.some((c) => c.id === id);
  const here = choices.filter((c) => !elsewhere(c.id)).map((c) => c.id);
  const members = wanted ? wanted.members.filter(there) : here.slice(0, 3);
  const lead = wanted && there(wanted.lead) ? wanted.lead : members.find((m) => !elsewhere(m)) ?? here[0] ?? "";
  return { lead, members };
}
