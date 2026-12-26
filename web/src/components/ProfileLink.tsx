import type { ProfileLinkItem } from "@/content/links";
import NewTabHint from "./NewTabHint";

export default function ProfileLink({ link, className }: { link: ProfileLinkItem; className?: string }) {
  if (!link.newTab) {
    return (
      <a className={className} href={link.href}>
        {link.label}
      </a>
    );
  }
  return (
    <a className={className} href={link.href} target="_blank" rel="noopener noreferrer">
      {link.label}
      <NewTabHint />
    </a>
  );
}
