import { Platform } from 'react-native';
import * as SecureStore from 'expo-secure-store';

export interface PairedServer {
  host: string;
  port: number;
  token: string;
  name: string;
}

const STORAGE_KEY = 'sofa_control_paired_server_v1';

export async function loadPairedServer(): Promise<PairedServer | null> {
  try {
    let raw: string | null = null;
    if (Platform.OS === 'web') {
      raw = typeof localStorage !== 'undefined' ? localStorage.getItem(STORAGE_KEY) : null;
    } else {
      raw = await SecureStore.getItemAsync(STORAGE_KEY);
    }
    if (!raw) return null;
    const parsed = JSON.parse(raw) as PairedServer;
    if (!parsed.host || !parsed.port || !parsed.token) {
      return null;
    }
    return parsed;
  } catch {
    return null;
  }
}

export async function savePairedServer(server: PairedServer): Promise<void> {
  const raw = JSON.stringify(server);
  if (Platform.OS === 'web') {
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(STORAGE_KEY, raw);
    }
    return;
  }
  await SecureStore.setItemAsync(STORAGE_KEY, raw);
}

export async function clearPairedServer(): Promise<void> {
  if (Platform.OS === 'web') {
    if (typeof localStorage !== 'undefined') {
      localStorage.removeItem(STORAGE_KEY);
    }
    return;
  }
  await SecureStore.deleteItemAsync(STORAGE_KEY);
}
