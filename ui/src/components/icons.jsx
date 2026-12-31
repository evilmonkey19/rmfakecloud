const baseProps = {
  viewBox: "0 0 24 24",
  fill: "none",
  stroke: "currentColor",
  strokeWidth: 1.75,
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
      <path d="M12 1.8l3.05 6.1 7 .98-5.02 4.87 1.19 6.95L12 17.4l-6.22 3.3 1.19-6.95L1.95 8.88l7-.98z" />
    </Svg>
  );
}

export function TagIcon(props) {
  return (
    <Svg {...props}>
      <path d="M2.5 10.5V4.2A1.7 1.7 0 0 1 4.2 2.5h6.3c.45 0 .88.18 1.2.5l8.8 8.8a1.7 1.7 0 0 1 0 2.4l-6.6 6.6a1.7 1.7 0 0 1-2.4 0l-8.8-8.8a1.7 1.7 0 0 1-.5-1.2z" />
      <circle cx="7.2" cy="7.2" r="1.3" />
    </Svg>
  );
}

export function TrashIcon(props) {
  return (
    <Svg {...props}>
      <path d="M2.5 6.3h19" />
      <path d="M8.8 6.3V4.1A1.4 1.4 0 0 1 10.2 2.7h3.6a1.4 1.4 0 0 1 1.4 1.4v2.2" />
      <path d="M5 6.3l.95 13.2a1.9 1.9 0 0 0 1.9 1.75h7.4a1.9 1.9 0 0 0 1.9-1.75L19 6.3" />
      <path d="M9.2 10.4v6.2M12 10.4v6.2M14.8 10.4v6.2" />
    </Svg>
  );
}


export function EmptyTrashIcon(props) {
  return (
    <Svg {...props}>
      <path d="M4 6.5h16" />
      <path d="M9 6.5V4.5h6v2" />
      <path d="M6.2 6.5l.7 12.3a1.6 1.6 0 0 0 1.6 1.5h7a1.6 1.6 0 0 0 1.6-1.5l.7-12.3" />
      <path d="M9.5 10.5l5 5M14.5 10.5l-5 5" />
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

export function PlusIcon(props) {
  return (
    <Svg {...props}>
      <path d="M12 4v16M4 12h16" />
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
    <Svg {...props} fill="currentColor" stroke="currentColor" strokeWidth="1">
      <path d="M12 1.8l3.05 6.1 7 .98-5.02 4.87 1.19 6.95L12 17.4l-6.22 3.3 1.19-6.95L1.95 8.88l7-.98z" />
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

export function EditIcon(props) {
  return (
    <Svg {...props}>
      <path d="M2.8 21.2l1.1-4.7L16.4 3.9a2.2 2.2 0 0 1 3.1 0l.6.6a2.2 2.2 0 0 1 0 3.1L7.5 20.1l-4.7 1.1z" />
      <path d="M14.7 5.6l3.7 3.7" />
      <path d="M3.9 16.5l3.6 3.6" />
    </Svg>
  );
}

export function MoveIcon(props) {
  return (
    <Svg {...props}>
      <rect x="2.5" y="2.5" width="19" height="19" rx="2" />
      <path d="M7.5 12h8.5" />
      <path d="M12.5 8.5L16 12l-3.5 3.5" />
    </Svg>
  );
}

export function DuplicateIcon(props) {
  return (
    <Svg {...props}>
      <rect x="8" y="8" width="13.5" height="13.5" rx="1.6" />
      <path d="M5.2 16H3.9A1.4 1.4 0 0 1 2.5 14.6V4A1.5 1.5 0 0 1 4 2.5h10.6A1.4 1.4 0 0 1 16 3.9v1.3" />
    </Svg>
  );
}

export function ExportIcon(props) {
  return (
    <Svg {...props}>
      <path d="M12 15.2V2.8" />
      <path d="M7.3 7.5L12 2.8l4.7 4.7" />
      <path d="M2.3 13.4v4.8A2.4 2.4 0 0 0 4.7 20.6h14.6a2.4 2.4 0 0 0 2.4-2.4v-4.8" />
    </Svg>
  );
}

export function DownloadIcon(props) {
  return (
    <Svg {...props}>
      <path d="M12 2.8v12.4" />
      <path d="M7.3 10.5L12 15.2l4.7-4.7" />
      <path d="M2.3 13.4v4.8A2.4 2.4 0 0 0 4.7 20.6h14.6a2.4 2.4 0 0 0 2.4-2.4v-4.8" />
    </Svg>
  );
}

export function MoreIcon(props) {
  return (
    <Svg {...props} strokeWidth="2.4">
      <circle cx="5" cy="12" r="0.6" fill="currentColor" />
      <circle cx="12" cy="12" r="0.6" fill="currentColor" />
      <circle cx="19" cy="12" r="0.6" fill="currentColor" />
    </Svg>
  );
}

export function ChevronUpIcon(props) {
  return (
    <Svg {...props}>
      <path d="M5 15l7-7 7 7" />
    </Svg>
  );
}

export function ChevronRightIcon(props) {
  return (
    <Svg {...props}>
      <path d="M9.5 5.5L16 12l-6.5 6.5" />
    </Svg>
  );
}

export function BackChevronIcon(props) {
  return (
    <Svg {...props} strokeWidth="1.78">
      <path d="M15.8 4.6L8.2 12l7.6 7.4" />
    </Svg>
  );
}

export function SelectionToolIcon(props) {
  return (
    <Svg {...props} strokeWidth="1.9">
      <rect x="0.9" y="0.9" width="4.2" height="4.2" rx="1.5" />
      <rect x="18.9" y="0.9" width="4.2" height="4.2" rx="1.5" />
      <rect x="0.9" y="18.9" width="4.2" height="4.2" rx="1.5" />
      <rect x="18.9" y="18.9" width="4.2" height="4.2" rx="1.5" />
      <path
        d="M8.2 3h8.3M8.2 21h8.3M3 8.2v8.3M21 8.2v8.3"
        strokeDasharray="3 2.3"
        strokeLinecap="butt"
      />
    </Svg>
  );
}

export function TextToolIcon(props) {
  return (
    <Svg {...props} strokeWidth="1.9">
      <path d="M2.9 1.5h18.2M2.9 1.5v3.5M21.1 1.5v3.5M12 1.5v20.8M8.1 22.3h7.8" />
    </Svg>
  );
}

export function PageOverviewIcon(props) {
  return (
    <Svg {...props} strokeWidth="1.9">
      <rect x="1" y="1" width="9.4" height="9.4" rx="0.8" />
      <rect x="13.7" y="1" width="9.4" height="9.4" rx="0.8" />
      <rect x="1" y="13.7" width="9.4" height="9.4" rx="0.8" />
      <rect x="13.7" y="13.7" width="9.4" height="9.4" rx="0.8" />
    </Svg>
  );
}

export function ViewerSearchIcon(props) {
  return (
    <Svg {...props} strokeWidth="1.9">
      <circle cx="10.35" cy="10.35" r="7.25" />
      <path d="M15.8 15.8l5.1 5.1" />
    </Svg>
  );
}

export function ViewerSettingsIcon(props) {
  return (
    <Svg {...props} strokeWidth="1.8">
      <path d="M4 7h7M15 7h5M4 17h5M13 17h7" />
      <circle cx="13" cy="7" r="2" />
      <circle cx="11" cy="17" r="2" />
    </Svg>
  );
}

export function TableOfContentsIcon(props) {
  return (
    <Svg {...props} strokeWidth="1.78">
      <path d="M4 6h16M8 12h12M8 18h12" />
      <circle cx="4.2" cy="12" r="0.9" fill="currentColor" stroke="none" />
      <circle cx="4.2" cy="18" r="0.9" fill="currentColor" stroke="none" />
    </Svg>
  );
}
