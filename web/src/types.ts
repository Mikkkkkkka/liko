import type { Dispatch, FormEvent, SetStateAction } from "react";

export type Setter<T> = Dispatch<SetStateAction<T>>;
export type FormHandler = (event: FormEvent<HTMLFormElement>) => void;
export type Role = "player" | "editor" | "admin";
export type Tab = "profiles" | "edit" | "users" | "audit";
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
export interface ServerStatus { available: boolean; state: string; profileId?: string; revision?: string }
export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "Неизвестная ошибка";
}
