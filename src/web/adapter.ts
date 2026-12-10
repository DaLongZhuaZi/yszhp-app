import { WebHarness } from "./harness";
import { WebServices } from "./services";

function createWebAdapter() {
  const harness = new WebHarness();
  const services = new WebServices(harness);
  return {
    Auth: services.authBinding(),
    Catalog: services.catalogBinding(),
    Search: services.searchBinding(),
    Mirror: services.mirrorBinding(),
    Library: services.libraryBinding(),
    Reader: services.readerBinding(),
    Office: services.officeBinding(),
    System: services.systemBinding(),
    Updater: services.updaterBinding(),
    Harness: {
      forgotPassword: async (email: string) => { await harness.api.forgotPassword(email.trim()); },
      resetPassword: async (email: string, code: string, password: string) => {
        await harness.api.resetPassword(email.trim(), code.trim(), password);
      },
      addCollectionItem: (collectionId: number, fileId: number) =>
        harness.addCollectionItem(collectionId, fileId),
      changePassword: (oldPassword: string, newPassword: string) =>
        harness.changePassword(oldPassword, newPassword),
      createCollection: (title: string) => harness.createCollection(title),
      getCollections: (page: number, pageSize: number) =>
        harness.getCollections(page, pageSize),
      getFavorites: (page: number, pageSize: number) =>
        harness.getFavorites(page, pageSize),
      getFileList: (forceRefresh: boolean) => harness.getFileList(forceRefresh),
      getMyUploads: (page: number, pageSize: number) =>
        harness.getMyUploads(page, pageSize),
      getSession: () => harness.getSession(),
      login: (email: string, password: string, token: string) => harness.login(email, password, token),
      logout: () => harness.logout(),
      previewFile: (fileId: number) => harness.previewFile(fileId),
      refresh: () => harness.refresh(),
      register: (email: string, password: string, token: string) => harness.register(email, password, token),
      reportFile: (fileId: number, reason: string) => harness.reportFile(fileId, reason),
      shareFile: (fileId: number, ttlMinutes: number) => harness.shareFile(fileId, ttlMinutes),
      toggleFavorite: (fileId: number) => harness.toggleFavorite(fileId),
      uploadFile: (file: File | string, opts?: Parameters<WebHarness["uploadFile"]>[1]) => {
        if (typeof file === "string") {
          return Promise.reject(new Error("Web 端请使用文件选择器上传 File 对象"));
        }
        return harness.uploadFile(file, opts);
      },
      verify: (email: string, code: string) => harness.verify(email, code),
      verifyResend: (email: string) => harness.verifyResend(email),
    },
    events: {
      downloadProgress: services.downloadBus,
      updateProgress: services.updateBus,
      uploadProgress: services.uploadBus,
    },
  };
}

let cachedAdapter: ReturnType<typeof createWebAdapter> | null = null;

export function getWebAdapter() {
  if (!cachedAdapter) {
    cachedAdapter = createWebAdapter();
  }
  return cachedAdapter;
}
