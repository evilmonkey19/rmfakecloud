import {useEffect} from "react";
import { BrowserRouter as Router, Route, Switch, useLocation } from "react-router-dom";
import { ToastContainer } from 'react-toastify';

import apiService from "./services/api.service";
import { AuthProvider, useAuthState } from "./common/useAuthContext";
import { startLiveSync } from "./common/liveSync";
import Role from "./common/Role";
import { PrivateRoute } from "./components/PrivateRoute";
import AppShell from "./components/AppShell";
import PasscodeResets, { PasscodeResetsProvider } from "./components/PasscodeResets";

import Login from "./pages/Login";
import Connect from "./pages/Connect";
import Integrations from "./pages/Integrations";
import Profile from "./pages/Profile";
import Admin from "./pages/Admin";
import ScreenShare from "./pages/ScreenShare";
import NoMatch from "./pages/404";
import LibraryPage from "./pages/Library";
import TagsPage from "./pages/Tags";
import TrashPage from "./pages/Trash";
import SearchPage from "./pages/Search";
import DocumentPage from "./pages/Document";
import { LibraryProvider } from "./library/store";
import { ImportProvider } from "./library/import";
import { OrganizeProvider } from "./library/organize";
import DevPage from "./pages/DevPage";
import ViewerPage from "./pages/Viewer";

import "react-toastify/dist/ReactToastify.css";

import "./App.scss"

import { pdfjs } from "react-pdf";
pdfjs.GlobalWorkerOptions.workerSrc = "/pdf.worker.min.mjs";

function AppContent() {
  const location = useLocation();
  const isDevPage = location.pathname.startsWith("/dev/page/");
  if (isDevPage) {
    return (
      <div style={{minHeight: "100vh", background: "#fff"}}>
        <Switch>
          <PrivateRoute exact path="/dev/page/:docid/:n" component={DevPage} />
          <Route component={NoMatch} />
        </Switch>
      </div>
    );
  }
  return (
    <Switch>
      <Route path="/login" component={Login} />
      <PrivateRoute path="/connect" component={Connect} />
      <PrivateRoute path="/pair" component={Connect} />
      <PrivateRoute exact path="/doc/:id" component={ViewerPage} />
      <PrivateRoute path="/" component={ShellRoutes} />
      <Route component={NoMatch} />
    </Switch>
  );
}

function ShellRoutes() {
  return (
    <PasscodeResetsProvider>
      <LibraryProvider>
        <ImportProvider>
          <OrganizeProvider>
            <AppShell>
              <PasscodeResets />
              <Switch>
                <Route exact path="/" render={() => <LibraryPage mode="root" />} />
                <Route
                  path="/documents/:itemId?"
                  render={() => <LibraryPage mode="root" />}
                />
                <Route path="/folder/:id" render={() => <LibraryPage mode="folder" />} />
                <Route path="/filter/:filter" render={() => <LibraryPage mode="filter" />} />
                <Route path="/tags" component={TagsPage} />
                <Route path="/trash" component={TrashPage} />
                <Route path="/search" component={SearchPage} />
                <Route path="/doc/:id" component={DocumentPage} />
                <Route path="/connect" component={Connect} />
                <Route path="/pair/app" component={Connect} />
                <Route path="/pair" component={Connect} />
                <Route path="/integrations" component={Integrations} />
                <Route path="/profile" component={Profile} />
                <Route path="/screenshare" component={ScreenShare} />
                <PrivateRoute path="/admin" roles={[Role.Admin]} component={Admin} />
                <Route component={NoMatch} />
              </Switch>
            </AppShell>
          </OrganizeProvider>
        </ImportProvider>
      </LibraryProvider>
    </PasscodeResetsProvider>
  );
}

function LiveSyncConnection() {
  const { state: { user } } = useAuthState();

  useEffect(() => {
    if (!user) return undefined;
    return startLiveSync();
  }, [user]);

  return null;
}

export default function App() {

  useEffect(() => {
    apiService.checkLogin()
  }, [])

  return (
    <>
      <AuthProvider>
        <LiveSyncConnection />
        <Router>
          <AppContent />
        </Router>
      </AuthProvider>
      <ToastContainer autoClose={2000} />
    </>
  );
}
