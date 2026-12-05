import geometry from "./geometry.json";

/** The approved artwork uses outlines, so it never depends on a loaded font. */
export function BrandLogo() {
  const artwork = geometry.layouts.horizontal;
  return (
    <span className="roostmail-brand">
      <svg
        viewBox={`0 0 ${artwork.width} ${artwork.height}`}
        width={artwork.width}
        height={artwork.height}
        fill="currentColor"
        stroke="none"
        aria-hidden="true"
        focusable="false"
      >
        {artwork.layers.map((layer) => (
          <g key={layer.part} transform={layer.transform}>
            <path
              d={geometry[layer.part as "mark" | "wordmark"].path}
              fillRule="evenodd"
            />
          </g>
        ))}
      </svg>
      <span className="visually-hidden">RoostMail</span>
    </span>
  );
}
