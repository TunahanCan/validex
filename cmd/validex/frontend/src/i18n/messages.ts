import { automationToolsMessages } from "./messages/automationTools.js";
import { backendMessages } from "./messages/backend.js";
import { backendLabMessages } from "./messages/backendLab.js";
import { backendErrorMessages } from "./messages/backendErrors.js";
import { backendAutomationErrorMessages } from "./messages/backendErrorsAutomation.js";
import { backendToolsErrorMessages } from "./messages/backendErrorsTools.js";
import { backendRequestErrorMessages } from "./messages/backendErrorsRequest.js";
import { coreMessages } from "./messages/core.js";
import { diagnosticsProtocolsMessages } from "./messages/diagnosticsProtocols.js";
import { requestMessages } from "./messages/requests.js";
import { performanceInsightsMessages } from "./messages/performanceInsights.js";
import { performanceControlsMessages } from "./messages/performanceControls.js";
import { performanceLoadMessages } from "./messages/performanceLoad.js";
import { performanceWorkbenchMessages } from "./messages/performanceWorkbench.js";
import { sidebarWorkspaceMessages } from "./messages/sidebarWorkspace.js";

export const supportedLocales = ["tr", "en"] as const;

export type Locale = (typeof supportedLocales)[number];

export const defaultLocale: Locale = "en";

const englishMessages = {
  ...coreMessages.en,
  ...backendMessages.en,
  ...backendErrorMessages.en,
  ...backendAutomationErrorMessages.en,
  ...backendToolsErrorMessages.en,
  ...backendRequestErrorMessages.en,
  ...requestMessages.en,
  ...performanceControlsMessages.en,
  ...performanceLoadMessages.en,
  ...performanceWorkbenchMessages.en,
  ...automationToolsMessages.en,
  ...diagnosticsProtocolsMessages.en,
  ...backendLabMessages.en,
  ...performanceInsightsMessages.en,
  ...sidebarWorkspaceMessages.en,
} as const;

export type TranslationKey = keyof typeof englishMessages;

const turkishMessages = {
  ...coreMessages.tr,
  ...backendMessages.tr,
  ...backendErrorMessages.tr,
  ...backendAutomationErrorMessages.tr,
  ...backendToolsErrorMessages.tr,
  ...backendRequestErrorMessages.tr,
  ...requestMessages.tr,
  ...performanceControlsMessages.tr,
  ...performanceLoadMessages.tr,
  ...performanceWorkbenchMessages.tr,
  ...automationToolsMessages.tr,
  ...diagnosticsProtocolsMessages.tr,
  ...backendLabMessages.tr,
  ...performanceInsightsMessages.tr,
  ...sidebarWorkspaceMessages.tr,
} satisfies Record<TranslationKey, string>;

export const messages: Readonly<
  Record<Locale, Readonly<Record<TranslationKey, string>>>
> = {
  en: englishMessages,
  tr: turkishMessages,
};

export type TranslationValues = Readonly<
  Record<string, string | number | boolean>
>;

export function translate(
  locale: Locale,
  key: TranslationKey,
  values?: TranslationValues,
): string {
  const template = messages[locale]?.[key] ?? messages[defaultLocale][key];
  if (!values) return template;

  return template.replace(/\{([a-zA-Z][a-zA-Z0-9]*)\}/g, (token, name) =>
    Object.prototype.hasOwnProperty.call(values, name)
      ? String(values[name])
      : token,
  );
}
