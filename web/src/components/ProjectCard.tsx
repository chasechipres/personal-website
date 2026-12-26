import Image from "next/image";
import NewTabHint from "./NewTabHint";
import ProjectMeta from "./ProjectMeta";
import styles from "./ProjectCard.module.css";

type Props = {
  title: string;
  description: string;
  tags: string[];
  repo: string;
  demo?: string;
  tryIt?: string;
  image: { src: string; width: number; height: number; alt: string };
};

// A project card (DESIGN.md): the whole card opens the live demo (or the Try it
// link, or the repo, when there is no demo), image on top, title, one muted line, tech
// tags, then Demo, Try it and GitHub links. The title's link stretches over the card;
// the pills sit above it as their own targets.
export default function ProjectCard({ title, description, tags, repo, demo, tryIt, image }: Props) {
  return (
    <article className={styles.card}>
      <div className={styles.media}>
        <Image
          className={styles.image}
          src={image.src}
          alt={image.alt}
          width={image.width}
          height={image.height}
          loading="lazy"
        />
      </div>
      <div className={styles.body}>
        <h3 className={styles.title}>
          <a className={styles.cardLink} href={demo ?? tryIt ?? repo} target="_blank" rel="noopener noreferrer">
            {title}
            <NewTabHint />
          </a>
        </h3>
        <p className={styles.description}>{description}</p>
        <ProjectMeta title={title} tags={tags} repo={repo} demo={demo} tryIt={tryIt} />
      </div>
    </article>
  );
}
