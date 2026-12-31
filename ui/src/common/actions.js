import apiService from "../services/api.service";

export async function loginUser(dispatch, loginPayload) {

  try {
    dispatch({ type: "REQUEST_LOGIN" });

    let user = await apiService.login(loginPayload)
    dispatch({
      type: "LOGIN_SUCCESS",
      payload: { user: user },
    });

    return user;
  } catch (error) {
    const message = error && error.status
      ? error.message
      : "Couldn't reach the server. Check your connection and try again.";
    dispatch({ type: "LOGIN_ERROR", error: message });
    return null;
  }
}

export async function logout(dispatch) {
  await apiService.logout()
  dispatch({ type: "LOGOUT" });
}
