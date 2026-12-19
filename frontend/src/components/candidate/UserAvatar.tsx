interface UserAvatarProps {
  fullName: string;
  size?: "sm" | "md" | "lg";
}

export function UserAvatar({ fullName, size = "md" }: UserAvatarProps) {
  const initials = fullName
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toLocaleUpperCase())
    .join("");

  // Same name, same color everywhere; styles decide whether the tone is shown.
  const tone = [...fullName].reduce((sum, char) => sum + char.charCodeAt(0), 0) % 4;

  return (
    <span className={`user-avatar user-avatar--${size}`} data-tone={tone} aria-hidden="true">
      {initials}
    </span>
  );
}
