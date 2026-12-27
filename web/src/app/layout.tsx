import type { Metadata } from "next";
import Link from "next/link";
import CurrentYear from "@/components/CurrentYear";
import ProfileLink from "@/components/ProfileLink";
import ThemeToggle from "@/components/ThemeToggle";
import { profileLinks } from "@/content/links";
import styles from "./layout.module.css";
import "./globals.css";

const title = "Chase Chipres";
const description =
  "Software Engineer · Problem Solver. I come up with lots of fun ideas and work my way through them in my free time, from a 3D canyon to a trading bot.";

// Link previews use app/opengraph-image.png. The canonical address is set per page, not
// here, so the 404 page doesn't claim to be the home page.
export const metadata: Metadata = {
  metadataBase: new URL("https://chasechipres.com"),
  title,
  description,
  openGraph: { type: "website", siteName: title, title, description, url: "/" },
  twitter: { card: "summary_large_image" },
};

// Applies a saved theme before first paint so dark-mode visitors never see a light flash.
const themeScript = `try{var t=localStorage.getItem("theme");if(t==="light"||t==="dark")document.documentElement.dataset.theme=t}catch(e){}`;

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body>
        <a className={styles.skip} href="#main">
          Skip to content
        </a>
        <header className={styles.nav}>
          <div className={styles.navInner}>
            <Link href="/" className={styles.home} aria-label="Chase Chipres, home">
              <span className={styles.monogram} aria-hidden="true">
                CC
              </span>
            </Link>
            <ThemeToggle />
          </div>
        </header>
        {children}
        <footer className={styles.footer}>
          <div className={styles.footerInner}>
            <ul className={styles.footerLinks}>
              {profileLinks.map((link) => (
                <li key={link.label}>
                  <ProfileLink link={link} />
                </li>
              ))}
            </ul>
            <p className={styles.meta}>
              Built with Next.js, served from Oracle Cloud. ©{" "}
              <CurrentYear built={new Date().getFullYear()} /> Chase Chipres
            </p>
          </div>
        </footer>
      </body>
    </html>
  );
}
