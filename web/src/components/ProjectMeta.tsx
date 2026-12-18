import styles from "./ProjectMeta.module.css";

type Props = {
  title: string;
  tags: string[];
  repo: string;
  demo?: string;
  demoLabel?: string;
};

// Tech tags and the Live demo (or Visit site) and GitHub links under a card's description.
// The links sit above a card's whole-card link, so each one is its own target.
export default function ProjectMeta({ title, tags, repo, demo, demoLabel = "Live demo" }: Props) {
  return (
    <>
      <ul className={styles.tags} aria-label={`${title} is built with`}>
        {tags.map((tag) => (
          <li key={tag} className={styles.tag}>
            {tag}
          </li>
        ))}
      </ul>
      <ul className={styles.links}>
        {demo && (
          <li>
            <a
              className={styles.pill}
              href={demo}
              target="_blank"
              rel="noopener noreferrer"
              aria-label={`${title}: ${demoLabel}`}
            >
              {demoLabel}
            </a>
          </li>
        )}
        <li>
          <a
            className={styles.pill}
            href={repo}
            target="_blank"
            rel="noopener noreferrer"
            aria-label={`${title} on GitHub`}
          >
            GitHub
          </a>
        </li>
      </ul>
    </>
  );
}
