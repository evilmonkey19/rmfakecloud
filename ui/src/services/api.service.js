import constants from "../common/constants";
import { jwtDecode } from "jwt-decode";

class ApiServices {
  header() {
    return {
      "Content-Type": "application/json",
    };
  }
  checkLogin() {
    if (localStorage.getItem("currentUser")) {
      return fetch(`${constants.ROOT_URL}/`, {
        method: "HEAD",
      }).then(handleError);
    }
  }
  login(loginData) {
    return fetch(`${constants.ROOT_URL}/login`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(loginData),
    })
      .then((r) => {
        if (!r.ok) {
          const error = new Error(
            r.status === 401
              ? "Incorrect email or password."
              : "The server could not complete the request. Please try again."
          );
          error.status = r.status;
          throw error;
        }
        return r.text();
      })
      .then((text) => {
        let user = jwtDecode(text);
        localStorage.setItem("currentUser", JSON.stringify(user));
        localStorage.setItem("authToken", text);
        return user;
      });
  }
  logout() {
    removeUser();
    fetch(`${constants.ROOT_URL}/logout`);
  }

  upload(parent, files) {
    const formData = new FormData();
    formData.append("parent", parent);
    files.forEach((f) => {
      // file extensions which are not lowecase break the upload

      // set the file extension to be lower case
      let sub = f.name.split(".")
      const ext = sub[sub.length - 1].toLowerCase()
      sub.pop()
      sub.push(ext)

      // copy file data to new (lowecase) file
      const newFile = new File([f], sub.join("."), {type: f.type});
      formData.append("file", newFile);
    });

    return fetch(`${constants.ROOT_URL}/documents/upload`, {
      method: "POST",
      body: formData,
    }).then(async (r) => {
      if (r.status === 409) {
        const body = await r.json();
        const err = new Error(body.error);
        err.status = 409;
        err.docId = body.docId;
        throw err;
      }
      if (!r.ok) {
        const body = await r.json();
        throw new Error(body.error || r.statusText);
      }
      return r.json();
    });
  }

  listPasscodeResets() {
    return fetch(`${constants.ROOT_URL}/passcode/resets`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  approvePasscodeReset(uuid) {
    return fetch(`${constants.ROOT_URL}/passcode/resets/${uuid}/approve`, {
      method: "POST",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  dismissPasscodeReset(uuid) {
    return fetch(`${constants.ROOT_URL}/passcode/resets/${uuid}`, {
      method: "DELETE",
      headers: this.header(),
    }).then((r) => handleError(r));
  }

  resetPassword(resetPasswordForm) {
    return fetch(`${constants.ROOT_URL}/profile`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({
        ...resetPasswordForm,
      }),
    });
  }

  listDocument() {
    return fetch(`${constants.ROOT_URL}/documents`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  library() {
    return fetch(`${constants.ROOT_URL}/library`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  search(query) {
    return fetch(`${constants.ROOT_URL}/search?q=${encodeURIComponent(query || "")}`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  documentPages(docId) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(docId)}/pages`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  searchDocument(docId, query) {
    return fetch(
      `${constants.ROOT_URL}/documents/${encodeURIComponent(docId)}/search?q=${encodeURIComponent(query || "")}`,
      {
        method: "GET",
        headers: this.header(),
      }
    ).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  documentThumbnail(id, page) {
    return fetch(
      `${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/thumbnail?page=${encodeURIComponent(page)}`,
      { method: "GET", headers: this.header() }
    ).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  addDocumentPages(id, data) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/pages`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(data || {}),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  moveDocumentPages(id, data) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/pages/move`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(data || {}),
    }).then((r) => {
      handleError(r);
      return null;
    });
  }
  duplicateDocumentPages(id, pageIds) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/pages/duplicate`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({ pageIds }),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  deleteDocumentPages(id, pageIds) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/pages/delete`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({ pageIds }),
    }).then((r) => {
      handleError(r);
      return null;
    });
  }
  tagDocumentPages(id, data) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/pages/tags`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(data || {}),
    }).then((r) => {
      handleError(r);
      return null;
    });
  }
  transferDocumentPages(id, data) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/pages/transfer`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(data || {}),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  exportDocumentPages(id, pageIds, type = "rmdoc") {
    const query = new URLSearchParams();
    query.set("type", type);
    if (pageIds && pageIds.length) query.set("pages", pageIds.join(","));
    return fetch(
      `${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/export?${query.toString()}`,
      { method: "GET", headers: this.header() }
    ).then(async (r) => {
      if (!r.ok) {
        handleError(r);
        return null;
      }
      const disposition = r.headers.get("Content-Disposition") || "";
      const match = /filename="?([^";]+)"?/i.exec(disposition);
      const filename = match ? match[1] : "pages.rmdoc";
      return { blob: await r.blob(), filename };
    });
  }

  updateDocumentOpened(id, page, keepalive = false) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/opened`, {
      method: "PUT",
      headers: this.header(),
      body: JSON.stringify({ page }),
      keepalive,
    }).then((r) => {
      if (!r.ok) return handleError(r);
      return null;
    });
  }
  getCode() {
    return fetch(`${constants.ROOT_URL}/newcode`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  getServerInfo() {
    return fetch(`${constants.ROOT_URL}/info`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  getConnectCode() {
    return fetch(`${constants.ROOT_URL}/connect/code`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }

  setDocumentTags(id, tags) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/tags`, {
      method: "PUT",
      headers: this.header(),
      body: JSON.stringify({ tags }),
    }).then((r) => handleError(r));
  }
  setPageTags(docId, pageId, tags) {
    return fetch(
      `${constants.ROOT_URL}/documents/${encodeURIComponent(docId)}/pages/${encodeURIComponent(pageId)}/tags`,
      {
        method: "PUT",
        headers: this.header(),
        body: JSON.stringify({ tags }),
      }
    ).then((r) => handleError(r));
  }
  renameTag(oldName, newName) {
    return fetch(`${constants.ROOT_URL}/tags/${encodeURIComponent(oldName)}`, {
      method: "PUT",
      headers: this.header(),
      body: JSON.stringify({ name: newName }),
    }).then((r) => handleError(r));
  }
  deleteTag(name) {
    return fetch(`${constants.ROOT_URL}/tags/${encodeURIComponent(name)}`, {
      method: "DELETE",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  deleteDocument(id) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}`, {
      method: "DELETE",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  trashDocument(id) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/trash`, {
      method: "POST",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  restoreDocument(id) {
    return fetch(`${constants.ROOT_URL}/documents/${encodeURIComponent(id)}/restore`, {
      method: "POST",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  emptyTrash() {
    return fetch(`${constants.ROOT_URL}/trash/empty`, {
      method: "POST",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  download(id, exportType) {
    let url = `${constants.ROOT_URL}/documents/${id}`;
    if (exportType) url += `?type=${exportType}`;
    return fetch(url, {
      method: "GET",
    }).then((r) => {
      handleError(r);
      return r.blob();
    });
  }

  createFolder(data) {
    return fetch(`${constants.ROOT_URL}/folders`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(data),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  updateDocument(data) {
    return fetch(`${constants.ROOT_URL}/documents`, {
      method: "PUT",
      headers: this.header(),
      body: JSON.stringify(data),
    }).then((r) => {
      handleError(r);
      return r;
    });
  }
  moveDocuments(documentIds, parentId) {
    return fetch(`${constants.ROOT_URL}/documents/move`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({ documentIds, parentId: parentId || "" }),
    }).then((r) => {
      handleError(r);
      return r;
    });
  }
  favoriteDocuments(documentIds, pinned) {
    return fetch(`${constants.ROOT_URL}/documents/favorite`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({ documentIds, pinned }),
    }).then((r) => {
      handleError(r);
      return r;
    });
  }
  tagDocuments(documentIds, add, remove) {
    return fetch(`${constants.ROOT_URL}/documents/tags`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({ documentIds, add, remove }),
    }).then((r) => {
      handleError(r);
      return r;
    });
  }
  duplicateDocuments(documentIds) {
    return fetch(`${constants.ROOT_URL}/documents/duplicate`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({ documentIds }),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  createNotebook(data) {
    return fetch(`${constants.ROOT_URL}/notebooks`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(data),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  createQuickSheet() {
    return fetch(`${constants.ROOT_URL}/quicksheets`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify({}),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  updateuser(usr) {
    return fetch(`${constants.ROOT_URL}/users`, {
      method: "PUT",
      headers: this.header(),
      body: JSON.stringify(usr),
    }).then((r) => handleError(r));
  }
  createuser(usr) {
    return fetch(`${constants.ROOT_URL}/users`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(usr),
    }).then((r) => handleError(r));
  }
  deleteuser(userid) {
    return fetch(`${constants.ROOT_URL}/users/${userid}`, {
      method: "DELETE",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  listUsers() {
    return fetch(`${constants.ROOT_URL}/users`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }

  listintegration() {
    return fetch(`${constants.ROOT_URL}/integrations`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  updateintegration(integration) {
    return fetch(`${constants.ROOT_URL}/integrations/${integration.id}`, {
      method: "PUT",
      headers: this.header(),
      body: JSON.stringify(integration),
    }).then((r) => handleError(r));
  }
  createintegration(integration) {
    return fetch(`${constants.ROOT_URL}/integrations`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(integration),
    }).then((r) => handleError(r));
  }
  deleteintegration(integrationid) {
    return fetch(`${constants.ROOT_URL}/integrations/${integrationid}`, {
      method: "DELETE",
      headers: this.header(),
    }).then((r) => handleError(r));
  }
  testIntegration(integration) {
    return fetch(`${constants.ROOT_URL}/integrations/test`, {
      method: "POST",
      headers: this.header(),
      body: JSON.stringify(integration),
    }).then(async (r) => {
      if (r.ok) return r.json();
      let message = r.statusText || `HTTP ${r.status}`;
      try {
        const data = await r.json();
        if (data && data.error) message = data.error;
      } catch (e) {
        // keep status message
      }
      throw new Error(message);
    });
  }
  exploreIntegration(integrationId, path = "") {
    const suffix = path ? `/${encodeURIComponent(path)}` : "/";
    return fetch(`${constants.ROOT_URL}/integrations/${integrationId}/explore${suffix}`, {
      method: "GET",
      headers: this.header(),
    }).then((r) => {
      handleError(r);
      return r.json();
    });
  }
  integrationDownloadUrl(integrationId, path) {
    return `${constants.ROOT_URL}/integrations/${integrationId}/download/${encodeURIComponent(path)}`;
  }
}

function removeUser(){
  localStorage.removeItem("currentUser");
  localStorage.removeItem("authToken");
}
function handleError(r) {
  if (!r.ok) {
    if (r.status === 401) {
      removeUser();
      window.location.reload(true);
      return
    }
    const contentType = r.headers.get("Content-Type") || "";
    if (contentType.startsWith("application/json")) {
      return r.json().then(d => {throw new Error((d && d.error) || r.statusText || `HTTP ${r.status}`)});
    }
    if (r.status === 400) {
      return r.text().then(text => {throw new Error(text || r.statusText)})
    }
    return Promise.reject(new Error(r.statusText || `HTTP ${r.status}`))
  }
}

const apiServices = new ApiServices()
export default apiServices
