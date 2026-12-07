export type Role = "player" | "editor" | "admin";
export interface User { id: number; username: string; role: Role }
export interface Mod { fileName: string; sha256: string; side: "client" | "server" | "both" }
export interface Configuration {
  name: string; minecraftVersion: string; loader: string; loaderVersion: string;
  image: string; memoryMb: number; gameMode: string; difficulty: string;
  maxPlayers: number; pvp: boolean; motd: string; mods: Mod[];
}
export interface Profile { id: string; revision: number; configuration: Configuration }
export interface VersionCatalog { minecraft: string[]; neoforge: Record<string, string[]> }
export interface AuditEntry { id: number; createdAt: string; actor: string; action: string; target: string }
