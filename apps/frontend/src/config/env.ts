import { z } from "zod";

const envVarsSchema = z.object({
  VITE_CLERK_PUBLISHABLE_KEY: z.string().optional().default(""),
  VITE_API_URL: z.string().optional().default("http://localhost:8080"),
  VITE_ENV: z.enum(["production", "development", "local"]).default("local"),
});

const rawEnv = {
  VITE_CLERK_PUBLISHABLE_KEY: import.meta.env?.VITE_CLERK_PUBLISHABLE_KEY,
  VITE_API_URL: import.meta.env?.VITE_API_URL,
  VITE_ENV: import.meta.env?.VITE_ENV,
};

const parseResult = envVarsSchema.safeParse(rawEnv);
const envVars = parseResult.success
  ? parseResult.data
  : {
      VITE_CLERK_PUBLISHABLE_KEY: "",
      VITE_API_URL: "http://localhost:8080",
      VITE_ENV: "local" as const,
    };

export const ENV = envVars.VITE_ENV;
export const API_URL = envVars.VITE_API_URL;
export const CLERK_PUBLISHABLE_KEY = envVars.VITE_CLERK_PUBLISHABLE_KEY;
