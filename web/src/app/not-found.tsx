import type { Metadata } from "next";
import Link from "next/link";
import styles from "./page.module.css";

export const metadata: Metadata = { title: "Page not found · Chase Chipres" };

export default function NotFound() {
  return (
    <main id="main" tabIndex={-1} className={styles.notFound}>
      <h1 className={styles.title}>Page not found</h1>
      <p className={styles.body}>That link is broken, or the page has moved.</p>
      <Link className={`${styles.pill} ${styles.notFoundHome}`} href="/">
        Go to the home page
      </Link>
    </main>
  );
}
