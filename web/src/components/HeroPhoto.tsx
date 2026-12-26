import hero640 from "@/images/hero-640.webp";
import hero1100 from "@/images/hero-1100.webp";
import hero1600 from "@/images/hero-1600.webp";
import heroJpg from "@/images/hero.jpg";

const srcSet = [hero640, hero1100, hero1600].map((i) => `${i.src} ${i.width}w`).join(", ");

// The slot's width in page.module.css: full width minus the gutters, then half of the
// 1200px container beside the intro.
const sizes =
  "(min-width: 1200px) 544px, (min-width: 1024px) calc(50vw - 56px), (min-width: 768px) calc(100vw - 48px), calc(100vw - 32px)";

// next/image can't resize in a static export, so the sizes are made ahead of time. Imported
// files get hashed names, which nginx caches for a year.
export default function HeroPhoto({ className, alt }: { className: string; alt: string }) {
  return (
    <picture>
      <source type="image/webp" srcSet={srcSet} sizes={sizes} />
      <img
        className={className}
        src={heroJpg.src}
        alt={alt}
        width={heroJpg.width}
        height={heroJpg.height}
        fetchPriority="high"
      />
    </picture>
  );
}
