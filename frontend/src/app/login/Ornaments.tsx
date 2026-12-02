import styles from "./login.module.css";

const leaves: [x: number, y: number, angle: number, size: number][] = [
  [40, 38, -30, 1],
  [78, 22, 40, 0.9],
  [96, 64, -20, 1.05],
  [134, 46, 48, 0.95],
  [150, 92, -10, 1.1],
  [190, 74, 55, 1],
  [200, 124, 5, 1.1],
  [238, 108, 62, 0.85],
];

function Branch({ className }: { className: string }) {
  return (
    <svg className={className} viewBox="0 0 280 170" fill="none" aria-hidden>
      <path d="M8 18C70 40 150 70 262 150" stroke="var(--leaf)" strokeWidth="3" strokeLinecap="round" opacity="0.8" />
      {leaves.map(([x, y, angle, size], index) => (
        <ellipse
          key={index}
          cx={x}
          cy={y}
          rx={26 * size}
          ry={10 * size}
          transform={`rotate(${angle} ${x} ${y})`}
          fill="var(--leaf)"
          opacity={index % 2 ? 0.7 : 0.9}
        />
      ))}
    </svg>
  );
}

export default function Ornaments() {
  return (
    <div className={styles.ornaments} aria-hidden>
      <svg className={styles.backdrop} viewBox="0 0 1440 1000" fill="none" preserveAspectRatio="xMidYMid slice">
        <path d="M480 1000V420C480 250 600 130 720 60C840 130 960 250 960 420V1000" />
        <path d="M530 1000V440C530 290 630 180 720 120C810 180 910 290 910 440V1000" />
        <circle cx="160" cy="880" r="260" />
        <circle cx="1300" cy="120" r="200" />
      </svg>
      <Branch className={styles.branchTop} />
      <Branch className={styles.branchBottom} />
      <span className={`${styles.dots} ${styles.dotsTop}`} />
      <span className={`${styles.dots} ${styles.dotsBottom}`} />
    </div>
  );
}
