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
    dispatch({ type: "LOGIN_ERROR", error: "Can't login: " + error.message});
    return null;
  }
}

export async function logout(dispatch) {
  await apiService.logout()
  dispatch({ type: "LOGOUT" });
}
