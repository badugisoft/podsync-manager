import changelogRaw from '../../../CHANGELOG.md?raw';

export interface InlineToken {
  type: 'text' | 'code' | 'bold' | 'link';
  content: string;
  href?: string;
}

export interface ChangelogSection {
  category: string;
  items: string[];
}

export interface ChangelogRelease {
  version: string;
  date: string | null;
  isUnreleased: boolean;
  compareUrl: string | null;
  sections: ChangelogSection[];
}

export function parseChangelog(raw: string): ChangelogRelease[] {
  const lines = raw.split(/\r?\n/);
  const refLinks = new Map<string, string>();

  // First pass: collect reference link definitions at bottom
  for (const line of lines) {
    const match = line.match(/^\[([^\]]+)\]:\s*(\S+)\s*$/);
    if (match) {
      refLinks.set(match[1].trim(), match[2].trim());
    }
  }

  const releases: ChangelogRelease[] = [];
  let currentRelease: ChangelogRelease | null = null;
  let currentSection: ChangelogSection | null = null;

  // Second pass: parse release headings, category sections, and bullet items
  for (const line of lines) {
    const releaseMatch = line.match(/^##\s+\[([^\]]+)\](?:\s*-\s*(\d{4}-\d{2}-\d{2}))?/);
    if (releaseMatch) {
      const version = releaseMatch[1].trim();
      const date = releaseMatch[2] ? releaseMatch[2].trim() : null;
      currentRelease = {
        version,
        date,
        isUnreleased: version.toLowerCase() === 'unreleased',
        compareUrl: refLinks.get(version) ?? null,
        sections: []
      };
      releases.push(currentRelease);
      currentSection = null;
      continue;
    }

    if (!currentRelease) continue;

    const sectionMatch = line.match(/^###\s+(.+)$/);
    if (sectionMatch) {
      currentSection = {
        category: sectionMatch[1].trim(),
        items: []
      };
      currentRelease.sections.push(currentSection);
      continue;
    }

    const itemMatch = line.match(/^-\s+(.+)$/);
    if (itemMatch && currentSection) {
      currentSection.items.push(itemMatch[1].trim());
    }
  }

  return releases.filter((release) => {
    if (!release.isUnreleased) return true;
    const totalItems = release.sections.reduce((acc, s) => acc + s.items.length, 0);
    return release.sections.length > 0 && totalItems > 0;
  });
}

export function getChangelogReleases(): ChangelogRelease[] {
  return parseChangelog(changelogRaw);
}

function isSafeHttpUrl(url: string): boolean {
  return /^https?:\/\//i.test(url);
}

export function parseInlineMarkdown(text: string): InlineToken[] {
  const tokens: InlineToken[] = [];
  const pattern = /(`[^`]+`|\*\*[^*]+\*\*|\[[^\]]+\]\([^)]+\))/g;
  let lastIndex = 0;

  for (const match of text.matchAll(pattern)) {
    const index = match.index ?? 0;
    if (index > lastIndex) {
      tokens.push({
        type: 'text',
        content: text.slice(lastIndex, index)
      });
    }

    const tokenText = match[0];
    if (tokenText.startsWith('`') && tokenText.endsWith('`')) {
      tokens.push({
        type: 'code',
        content: tokenText.slice(1, -1)
      });
    } else if (tokenText.startsWith('**') && tokenText.endsWith('**')) {
      tokens.push({
        type: 'bold',
        content: tokenText.slice(2, -2)
      });
    } else {
      const linkMatch = tokenText.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
      if (linkMatch && isSafeHttpUrl(linkMatch[2].trim())) {
        tokens.push({
          type: 'link',
          content: linkMatch[1],
          href: linkMatch[2].trim()
        });
      } else {
        tokens.push({
          type: 'text',
          content: tokenText
        });
      }
    }

    lastIndex = index + tokenText.length;
  }

  if (lastIndex < text.length) {
    tokens.push({
      type: 'text',
      content: text.slice(lastIndex)
    });
  }

  return tokens;
}
