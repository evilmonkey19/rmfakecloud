const baseProps = {
  viewBox: "0 0 24 24",
  fill: "none",
  stroke: "currentColor",
  strokeWidth: 1.8,
  strokeLinecap: "round",
  strokeLinejoin: "round",
  "aria-hidden": "true",
  focusable: "false",
};

function Svg({ size = 22, children, ...rest }) {
  return (
    <svg width={size} height={size} {...baseProps} {...rest}>
      {children}
    </svg>
  );
}

export function MyFilesIcon(props) {
  return (
    <Svg {...props}>
      <rect x="3" y="5" width="18" height="14" rx="1.5" />
      <path d="M3 15h18" />
    </Svg>
  );
}

export function NotebookIcon(props) {
  return (
    <Svg {...props}>
      <rect x="6" y="3" width="14" height="18" rx="1.5" />
      <path d="M6 8H4.5M6 12H4.5M6 16H4.5" />
    </Svg>
  );
}

export function PdfIcon(props) {
  return (
    <Svg {...props}>
      <path d="M6 3h10l4 4v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z" />
      <path d="M16 3v4h4" />
    </Svg>
  );
}

export function EbookIcon(props) {
  return (
    <Svg {...props}>
      <rect x="4" y="3" width="16" height="18" rx="1.5" />
      <path d="M9 3v18" />
    </Svg>
  );
}

export function FavoriteIcon(props) {
  return (
    <Svg {...props}>
      <path d="M12 3.6l2.6 5.3 5.9.9-4.3 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8L3.5 9.8l5.9-.9z" />
    </Svg>
  );
}

export function TagIcon(props) {
  return (
    <Svg {...props}>
      <path d="M3.5 11.2V4.5a1 1 0 0 1 1-1h6.7a1 1 0 0 1 .7.3l8.1 8.1a1 1 0 0 1 0 1.4l-6.7 6.7a1 1 0 0 1-1.4 0l-8.1-8.1a1 1 0 0 1-.3-.7z" />
      <circle cx="7.8" cy="7.8" r="1.2" />
    </Svg>
  );
}

export function TrashIcon(props) {
  return (
    <Svg {...props}>
      <path d="M3 7h18" />
      <path d="M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2" />
      <path d="M6 7l.8 12a1.5 1.5 0 0 0 1.5 1.4h7.4a1.5 1.5 0 0 0 1.5-1.4L18 7" />
      <path d="M10 11v5M14 11v5" />
    </Svg>
  );
}

export function NotebookPlusIcon(props) {
  return (
    <Svg {...props}>
      <path d="M16 21H7.5A1.5 1.5 0 0 1 6 19.5v-15A1.5 1.5 0 0 1 7.5 3h11A1.5 1.5 0 0 1 20 4.5V13" />
      <path d="M6 8H4.5M6 12H4.5M6 16H4.5" />
      <path d="M19 16v6M16 19h6" />
    </Svg>
  );
}

export function FolderPlusIcon(props) {
  return (
    <Svg {...props}>
      <path d="M20 13V9a1.5 1.5 0 0 0-1.5-1.5h-8l-2-2h-4A1.5 1.5 0 0 0 3 7v11.5A1.5 1.5 0 0 0 4.5 20H13" />
      <path d="M19 15v6M16 18h6" />
    </Svg>
  );
}

export function QuickSheetsIcon(props) {
  return (
    <Svg {...props}>
      <path d="M19 12V4a1 1 0 0 0-1-1H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h6" />
      <path d="M19 15v6M16 18h6" />
    </Svg>
  );
}

export function ImportIcon(props) {
  return (
    <Svg {...props}>
      <path d="M12 3v11M8 10l4 4 4-4" />
      <path d="M4 14v5a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-5" />
    </Svg>
  );
}

export function SearchIcon(props) {
  return (
    <Svg {...props}>
      <circle cx="11" cy="11" r="6.5" />
      <path d="M16 16l4.5 4.5" />
    </Svg>
  );
}

export function MenuIcon(props) {
  return (
    <Svg {...props}>
      <path d="M4 7h16M4 12h16M4 17h16" />
    </Svg>
  );
}

export function CloseIcon(props) {
  return (
    <Svg {...props}>
      <path d="M6 6l12 12M18 6L6 18" />
    </Svg>
  );
}

export function ChevronDownIcon(props) {
  return (
    <Svg {...props}>
      <path d="M7 10l5 5 5-5" />
    </Svg>
  );
}

export function FolderFilledIcon(props) {
  return (
    <Svg {...props} fill="currentColor" stroke="none">
      <path d="M0.5 5.2A1.6 1.6 0 0 1 2.1 3.6h5.6c.5 0 1 .2 1.35.58l1.7 1.86h9.15A1.6 1.6 0 0 1 22.9 7.64v11.6a1.7 1.7 0 0 1-1.7 1.7H2.2a1.7 1.7 0 0 1-1.7-1.7V5.2z" />
    </Svg>
  );
}

export function StarFilledIcon(props) {
  return (
    <Svg {...props} fill="currentColor" stroke="none">
      <path d="M12 2.6l2.78 5.63 6.22.9-4.5 4.39 1.06 6.2L12 16.8l-5.56 2.92 1.06-6.2L3 9.13l6.22-.9L12 2.6z" />
    </Svg>
  );
}

export function ChevronLeftIcon(props) {
  return (
    <Svg {...props}>
      <path d="M14.5 5.5L8 12l6.5 6.5" />
    </Svg>
  );
}

export function ChevronWideIcon(props) {
  return (
    <Svg {...props} strokeWidth="2">
      <path d="M5 9l7 7 7-7" />
    </Svg>
  );
}

export function CheckIcon(props) {
  return (
    <Svg {...props}>
      <path d="M5 12.5l4.5 4.5L19 7.5" />
    </Svg>
  );
}
