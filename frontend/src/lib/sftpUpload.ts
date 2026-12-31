/**
 * Turns a browser file selection (a file picker, a folder picker or a drop)
 * into a flat list of files to upload plus the remote directories that must
 * exist first. The SFTP API is one request per file and has no recursive
 * upload, so the Files view creates the hierarchy with `mkdir` (treating
 * `file_exists` as success) and queues each file separately.
 */

/** One file destined for a remote directory under the current folder. */
export interface PendingUpload {
  file: File;
  /** Display name; includes the relative folder path for folder uploads. */
  name: string;
  /** Directory segments relative to the upload target, e.g. ['restore','sub']. */
  relativeDirs: string[];
}

/** Files picked with `<input type="file" multiple>`: no folder structure. */
export function filesFromPicker(files: File[]): PendingUpload[] {
  return files.map((file) => ({
    file,
    name: file.name,
    relativeDirs: [],
  }));
}

/**
 * Files from `<input type="file" webkitdirectory>` or a folder drop, where
 * `webkitRelativePath` is `folder/sub/file.ext`. The folder name itself is the
 * first directory segment, so picking `restore/` creates `restore/` remotely.
 */
export function filesFromRelativePaths(files: File[]): PendingUpload[] {
  return files.map((file) => {
    const relative = (file.webkitRelativePath || file.name).split('/').filter(Boolean);
    const name = relative.join('/') || file.name;
    return {
      file,
      name,
      relativeDirs: relative.slice(0, -1),
    };
  });
}

/** Every directory (and its parents) that must exist for these uploads. */
export function requiredDirectories(uploads: PendingUpload[]): string[][] {
  const seen = new Set<string>();
  const directories: string[][] = [];
  for (const upload of uploads) {
    for (let depth = 1; depth <= upload.relativeDirs.length; depth += 1) {
      const parts = upload.relativeDirs.slice(0, depth);
      const key = parts.join('/');
      if (seen.has(key)) continue;
      seen.add(key);
      directories.push(parts);
    }
  }
  // Shallowest first so a parent exists before its children are created.
  directories.sort((a, b) => a.length - b.length);
  return directories;
}

interface FileSystemEntryLike {
  isFile: boolean;
  isDirectory: boolean;
  name: string;
  fullPath?: string;
}

interface FileSystemFileEntryLike extends FileSystemEntryLike {
  file?: (success: (file: File) => void, error?: (error: unknown) => void) => void;
}

interface FileSystemDirectoryEntryLike extends FileSystemEntryLike {
  createReader?: () => {
    readEntries: (success: (entries: FileSystemEntryLike[]) => void, error?: (error: unknown) => void) => void;
  };
}

function readFile(entry: FileSystemFileEntryLike): Promise<File | null> {
  return new Promise((resolve) => {
    if (!entry.file) {
      resolve(null);
      return;
    }
    try {
      entry.file(
        (file) => resolve(file),
        () => resolve(null),
      );
    } catch {
      resolve(null);
    }
  });
}

/**
 * Reads a dropped directory entry recursively. `webkitGetAsEntry()` is the
 * only way to get folder contents from a drop; when the browser does not
 * provide it (or an entry cannot be read) the caller falls back to
 * `dataTransfer.files`.
 */
async function readDirectory(
  entry: FileSystemDirectoryEntryLike,
  trail: string[],
): Promise<PendingUpload[]> {
  const results: PendingUpload[] = [];
  if (!entry.createReader) return results;
  const reader = entry.createReader();
  const name = entry.name || trail[trail.length - 1] || '';
  const nextTrail = name ? [...trail, name] : trail;
  for (;;) {
    const batch = await new Promise<FileSystemEntryLike[]>((resolve) => {
      try {
        reader.readEntries(
          (entries) => resolve(entries),
          () => resolve([]),
        );
      } catch {
        resolve([]);
      }
    });
    if (batch.length === 0) break;
    for (const child of batch) {
      if (child.isDirectory) {
        results.push(...(await readDirectory(child as FileSystemDirectoryEntryLike, nextTrail)));
      } else if (child.isFile) {
        const file = await readFile(child as FileSystemFileEntryLike);
        if (!file) continue;
        results.push({
          file,
          name: [...nextTrail, child.name].join('/'),
          relativeDirs: nextTrail,
        });
      }
    }
  }
  return results;
}

/**
 * Collects files from a drop. Returns `null` when the browser exposes no
 * entry API for this drop (the caller then uses `dataTransfer.files`).
 */
export async function filesFromDrop(dataTransfer: DataTransfer): Promise<PendingUpload[] | null> {
  const items = Array.from(dataTransfer.items ?? []);
  const entries: FileSystemEntryLike[] = [];
  for (const item of items) {
    if (item.kind !== 'file') continue;
    const entry = (item as DataTransferItem & { webkitGetAsEntry?: () => FileSystemEntryLike | null })
      .webkitGetAsEntry?.();
    if (entry) entries.push(entry);
  }
  if (entries.length === 0) return null;

  const uploads: PendingUpload[] = [];
  for (const entry of entries) {
    if (entry.isDirectory) {
      uploads.push(...(await readDirectory(entry as FileSystemDirectoryEntryLike, [])));
    } else if (entry.isFile) {
      const file = await readFile(entry as FileSystemFileEntryLike);
      if (file) {
        uploads.push({ file, name: entry.name, relativeDirs: [] });
      }
    }
  }
  return uploads;
}

/** Plain files from a drop when the entry API is unavailable. */
export function filesFromDataTransferFiles(dataTransfer: DataTransfer): PendingUpload[] {
  return filesFromPicker(Array.from(dataTransfer.files ?? []));
}
