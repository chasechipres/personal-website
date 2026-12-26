// Tells screen reader users that a link opens a new tab. A link with an aria-label
// needs the words in the label instead, since a label replaces the link's text.
export const newTabHint = "(opens in new tab)";

export default function NewTabHint() {
  return <span className="visuallyHidden"> {newTabHint}</span>;
}
