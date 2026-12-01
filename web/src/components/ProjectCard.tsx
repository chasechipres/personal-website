import Image from "next/image";
import styles from "./ProjectCard.module.css";

type Props = {
  title: string;
  description: string;
  href: string;
  image: { src: string; width: number; height: number; alt: string };
};

// A project card (DESIGN.md): the whole card is the link, image on top,
// title, then one muted line.
export default function ProjectCard({ title, description, href, image }: Props) {
  return (
    <a className={styles.card} href={href} target="_blank" rel="noopener noreferrer">
      <div className={styles.media}>
        <Image
          className={styles.image}
          src={image.src}
          alt={image.alt}
          width={image.width}
          height={image.height}
        />
      </div>
      <div className={styles.body}>
        <h3 className={styles.title}>{title}</h3>
        <p className={styles.description}>{description}</p>
      </div>
    </a>
  );
}
