interface BadgeProps {
  label: string;
  title?: string;
}

export function Badge({ label, title }: BadgeProps) {
  return (
    <span className={`badge badge-${label.toLowerCase().replace(/_/g, "-")}`} title={title}>
      {label}
    </span>
  );
}
