import axios from 'axios';
import { ArrowLeft, ShieldCheck } from 'lucide-react';
import { useNavigate } from 'react-router-dom';

import React, { useCallback, useEffect, useRef, useState } from 'react';

import { useAuth } from '../context/AuthContext';
import { useTranslation } from '../i18n';
import { api } from '../services/api';

const formatAuthError = (err: unknown): string => {
  let msg = 'Authentication failed';
  if (axios.isAxiosError(err)) {
    if (err.code === 'ERR_NETWORK') {
      return 'Backend unavailable. Start NaviServer daemon and try again.';
    }
    if (err.response?.status === 429) {
      const retryAfter = err.response.headers?.['retry-after'];
      if (retryAfter) {
        return `Too many attempts. Please wait ${retryAfter}s and try again.`;
      }
      return 'Too many attempts. Please wait a moment and try again.';
    }
    const data = err.response?.data;
    if (typeof data === 'string' && data.trim()) {
      return data.trim();
    }
    if (
      data &&
      typeof data === 'object' &&
      'error' in data &&
      typeof (data as { error?: unknown }).error === 'string'
    ) {
      return (data as { error: string }).error;
    }
    msg = err.message || msg;
  } else if (err instanceof Error) {
    msg = err.message;
  }
  return msg;
};

const Login: React.FC = () => {
  const [isSetup, setIsSetup] = useState(false);
  const [setupChecked, setSetupChecked] = useState(false);
  const [canToggle, setCanToggle] = useState(true);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [challengeToken, setChallengeToken] = useState<string | null>(null);
  const [twoFactorCode, setTwoFactorCode] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const { login } = useAuth();
  const { t } = useTranslation();
  const navigate = useNavigate();
  const isCheckingSetupRef = useRef(false);

  const usernameError = username.includes(' ')
    ? t('login.usernameSpacesError')
    : '';

  const checkSetupStatus = useCallback(async () => {
    if (isCheckingSetupRef.current) return;
    isCheckingSetupRef.current = true;
    try {
      const response = await api.checkSetup();
      if (response.data.setup_needed) {
        setIsSetup(true);
        setCanToggle(false);
      } else {
        setIsSetup(false);
        setCanToggle(false);
      }
      setError('');
      setSetupChecked(true);
    } catch (err) {
      if (axios.isAxiosError(err) && err.code === 'ERR_NETWORK') {
        setError('Backend unavailable. Start NaviServer daemon and try again.');
      } else {
        setError('Failed to check setup status.');
      }
      setSetupChecked(true);
    } finally {
      isCheckingSetupRef.current = false;
    }
  }, []);

  useEffect(() => {
    const initialCheck = window.setTimeout(() => {
      void checkSetupStatus();
    }, 0);
    const retryOnRecovery = () => {
      void checkSetupStatus();
    };
    window.addEventListener('network-recovered', retryOnRecovery);
    return () => {
      window.clearTimeout(initialCheck);
      window.removeEventListener('network-recovered', retryOnRecovery);
    };
  }, [checkSetupStatus]);

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setError('');

    if (username.includes(' ')) {
      setError('Username cannot contain spaces');
      return;
    }

    setSubmitting(true);
    try {
      const response = isSetup
        ? await api.setup(username, password)
        : await api.login(username, password);

      const data = response.data;
      if (!isSetup && data.requires_2fa && data.challenge_token) {
        setChallengeToken(data.challenge_token);
        setTwoFactorCode('');
        return;
      }

      if (data.user) {
        login('', data.user);
        navigate('/');
      } else {
        setError('Invalid authentication response.');
      }
    } catch (err) {
      setError(formatAuthError(err));
    } finally {
      setSubmitting(false);
    }
  };

  const handleVerify2FA = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!challengeToken) return;
    setError('');

    const code = twoFactorCode.trim();
    if (!code) {
      setError('Enter your 6-digit authenticator code or a recovery code.');
      return;
    }

    setSubmitting(true);
    try {
      const response = await api.verify2FA(challengeToken, code);
      const data = response.data;
      if (data.user) {
        login('', data.user);
        navigate('/');
      } else {
        setError('Invalid verification response.');
      }
    } catch (err) {
      setError(formatAuthError(err));
    } finally {
      setSubmitting(false);
    }
  };

  const handleCancel2FA = () => {
    setChallengeToken(null);
    setTwoFactorCode('');
    setError('');
  };

  if (!setupChecked) {
    return null;
  }

  return (
    <div className="tw:relative tw:z-[9999] tw:box-border tw:flex tw:min-h-screen tw:w-full tw:items-center tw:justify-center tw:bg-bg-dark tw:p-5">
      <div className="tw:w-full tw:max-w-[440px] tw:rounded-3xl tw:border tw:border-white/8 tw:bg-[rgba(30,30,35,0.6)] tw:p-8 tw:shadow-[0_25px_50px_-12px_rgba(0,0,0,0.5)] tw:backdrop-blur-2xl tw:animate-[fadeIn_0.6s_ease-out] tw:max-[480px]:max-w-[calc(100%-20px)] tw:max-[480px]:rounded-xl tw:max-[480px]:p-6">
        {challengeToken ? (
          <>
            <div className="tw:mb-6 tw:flex tw:flex-col tw:items-center tw:text-center">
              <div className="tw:mb-3 tw:flex tw:h-12 tw:w-12 tw:items-center tw:justify-center tw:rounded-2xl tw:border tw:border-primary/30 tw:bg-primary/15 tw:text-primary">
                <ShieldCheck size={24} />
              </div>
              <h2 className="tw:m-0 tw:bg-gradient-to-r tw:from-white tw:to-indigo-300 tw:bg-clip-text tw:text-[1.75rem] tw:font-bold tw:tracking-[-0.025em] tw:text-transparent tw:max-[480px]:text-xl">
                {t('login.twoFactorTitle')}
              </h2>
              <p className="tw:mb-0 tw:mt-2 tw:text-sm tw:text-slate-400">
                {t('login.twoFactorSubtitle')}
              </p>
            </div>

            {error && (
              <div
                role="alert"
                className="tw:mb-6 tw:flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-xl tw:border tw:border-red-500/20 tw:bg-red-500/10 tw:p-4 tw:text-center tw:text-[0.9rem] tw:text-red-400"
              >
                {error}
              </div>
            )}

            <form onSubmit={handleVerify2FA}>
              <div className="tw:mb-6 tw:max-[480px]:mb-4">
                <label
                  htmlFor="login-2fa-code"
                  className="tw:mb-2 tw:block tw:text-[0.9rem] tw:font-medium tw:text-slate-400 tw:max-[480px]:text-xs"
                >
                  {t('login.twoFactorCodeLabel')}
                </label>
                <input
                  id="login-2fa-code"
                  type="text"
                  autoComplete="one-time-code"
                  placeholder="123456 or ABCD-EFGH"
                  className="tw:box-border tw:w-full tw:rounded-xl tw:border tw:border-white/10 tw:bg-black/30 tw:px-4 tw:py-3 tw:font-mono tw:text-base tw:tracking-widest tw:text-white tw:outline-none tw:transition-all tw:duration-200 tw:focus:border-primary tw:focus:bg-black/50 tw:focus:ring-4 tw:focus:ring-primary/15 tw:max-[480px]:px-3.5 tw:max-[480px]:py-2.5"
                  value={twoFactorCode}
                  onChange={(e) => setTwoFactorCode(e.target.value)}
                  autoFocus
                  required
                />
              </div>
              <button
                type="submit"
                className="tw:mt-2 tw:w-full tw:cursor-pointer tw:rounded-xl tw:border-0 tw:bg-gradient-to-r tw:from-primary tw:to-indigo-600 tw:px-4 tw:py-3.5 tw:text-base tw:font-semibold tw:text-white tw:transition-all tw:duration-300 tw:hover:-translate-y-0.5 tw:hover:shadow-[0_8px_20px_rgba(79,70,229,0.4)] tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
                disabled={submitting || !twoFactorCode.trim()}
              >
                {submitting ? t('login.verifying') : t('login.verify')}
              </button>
            </form>

            <div className="tw:mt-5 tw:text-center">
              <button
                type="button"
                className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-1.5 tw:border-0 tw:bg-transparent tw:p-2 tw:text-[0.9rem] tw:text-slate-400 tw:transition-colors tw:hover:text-white"
                onClick={handleCancel2FA}
              >
                <ArrowLeft size={16} />
                {t('login.backToLogin')}
              </button>
            </div>
          </>
        ) : (
          <>
            <h2 className="tw:mb-8 tw:mt-0 tw:bg-gradient-to-r tw:from-white tw:to-indigo-300 tw:bg-clip-text tw:text-center tw:text-[2rem] tw:font-bold tw:tracking-[-0.025em] tw:text-transparent tw:max-[480px]:mb-5 tw:max-[480px]:text-xl">
              {isSetup ? t('login.firstTimeSetup') : t('login.title')}
            </h2>
            {error && (
              <div
                role="alert"
                className="tw:mb-6 tw:flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-xl tw:border tw:border-red-500/20 tw:bg-red-500/10 tw:p-4 tw:text-center tw:text-[0.9rem] tw:text-red-400"
              >
                {error}
              </div>
            )}
            <form onSubmit={handleSubmit}>
              <div className="tw:mb-6 tw:max-[480px]:mb-4">
                <label
                  htmlFor="login-username"
                  className="tw:mb-2 tw:block tw:text-[0.9rem] tw:font-medium tw:text-slate-400 tw:max-[480px]:text-xs"
                >
                  {t('login.username')}
                </label>
                <input
                  id="login-username"
                  type="text"
                  className="tw:box-border tw:w-full tw:rounded-xl tw:border tw:border-white/10 tw:bg-black/30 tw:px-4 tw:py-3 tw:text-base tw:text-white tw:outline-none tw:transition-all tw:duration-200 tw:focus:border-primary tw:focus:bg-black/50 tw:focus:ring-4 tw:focus:ring-primary/15 tw:max-[480px]:px-3.5 tw:max-[480px]:py-2.5"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  required
                />
                {usernameError && (
                  <div className="tw:mt-1 tw:flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-xl tw:border tw:border-red-500/20 tw:bg-red-500/10 tw:p-4 tw:text-center tw:text-[0.9rem] tw:text-red-400">
                    {usernameError}
                  </div>
                )}
              </div>
              <div className="tw:mb-6 tw:max-[480px]:mb-4">
                <label
                  htmlFor="login-password"
                  className="tw:mb-2 tw:block tw:text-[0.9rem] tw:font-medium tw:text-slate-400 tw:max-[480px]:text-xs"
                >
                  {t('login.password')}
                </label>
                <input
                  id="login-password"
                  type="password"
                  className="tw:box-border tw:w-full tw:rounded-xl tw:border tw:border-white/10 tw:bg-black/30 tw:px-4 tw:py-3 tw:text-base tw:text-white tw:outline-none tw:transition-all tw:duration-200 tw:focus:border-primary tw:focus:bg-black/50 tw:focus:ring-4 tw:focus:ring-primary/15 tw:max-[480px]:px-3.5 tw:max-[480px]:py-2.5"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </div>
              <button
                type="submit"
                className="tw:mt-2 tw:w-full tw:cursor-pointer tw:rounded-xl tw:border-0 tw:bg-gradient-to-r tw:from-primary tw:to-indigo-600 tw:px-4 tw:py-3.5 tw:text-base tw:font-semibold tw:text-white tw:transition-all tw:duration-300 tw:hover:-translate-y-0.5 tw:hover:shadow-[0_8px_20px_rgba(79,70,229,0.4)] tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
                disabled={submitting || !!usernameError}
              >
                {submitting
                  ? t('login.signingIn')
                  : isSetup
                    ? t('login.createAdminAccount')
                    : t('login.title')}
              </button>
            </form>
            {canToggle && (
              <div className="tw:mt-6 tw:text-center">
                <button
                  type="button"
                  className="tw:cursor-pointer tw:border-0 tw:bg-transparent tw:p-2 tw:text-[0.9rem] tw:text-slate-500 tw:transition-colors tw:hover:text-primary tw:max-[480px]:text-xs"
                  onClick={() => setIsSetup(!isSetup)}
                >
                  {isSetup
                    ? t('login.alreadyHaveAccount')
                    : t('login.needSetup')}
                </button>
              </div>
            )}
          </>
        )}
      </div>
    </div>
  );
};

export default Login;
