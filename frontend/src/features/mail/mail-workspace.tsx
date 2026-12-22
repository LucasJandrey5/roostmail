"use client";

import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { useLocale, useTranslations } from "next-intl";
import { useInboxCheck } from "./use-inbox-check";
import { useMessageDate } from "./use-message-date";
import { useSearchParams } from "next/navigation";
import {
  Archive,
  ArrowLeft,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  EllipsisVertical,
  Check,
  Copy,
  RefreshCw,
  Mail,
  MailCheck,
  MailOpen,
  Menu,
  Plus,
  SquarePen,
  Settings,
  Star,
  Inbox as InboxIcon,
  Paperclip,
  Send,
  ShieldAlert,
  Trash2,
} from "lucide-react";
import { APIError, leaveOnExpired, type User } from "@/lib/api/auth";
import { Feedback } from "@/features/auth/auth-forms";
import { InboxRail } from "./inbox-rail";
import { navigationChanged } from "./inbox-navigation";
import { MailNavigation, useMobileMail } from "./mail-navigation";
import { useRowLongPress } from "./use-row-long-press";
import { SearchControls } from "./search-controls";
import { CaptureList } from "./capture-list";
import { Composer, type ComposerHandle } from "./composer";
import { DraftList } from "./composition/draft-list";
import {
  emptyDraft,
  writeRecovery,
  uuid,
  type DraftContent,
} from "@/lib/draft-recovery";
import { replyRecipients, replySubject } from "./address-display";
import { FavoriteButton, FavoriteContext } from "./favorite-button";
import { MessageReader } from "./message-reader";
import { PlacementButton } from "./placement-button";
import { RowActions } from "./row-actions";
import { SenderAvatar } from "./sender-avatar";
import { addressDisplay } from "./address-display";
import {
  mailViews,
  loadInbox,
  loadInboxes,
  loadStatus,
  loadThreads,
  senderAvatarPath,
  loadSearch,
  saveSharedReading,
  type BulkReadInput,
  type MailStatus,
  type SearchInput,
  type SearchPage,
  type Message,
  type FavoriteResult,
  type PlacementResult,
  type ThreadPage,
  navigateMail,
  type Folder,
  type Inbox,
  type Thread,
} from "./api";
import { useResource } from "./use-resource";
import { useMailEvents } from "./use-mail-events";
import { useMailLayout, type MailLayout } from "./layout-preference";
import styles from "./mail.module.css";

const icons = {
  inbox: InboxIcon,
  favorites: Star,
  sent: Send,
  archive: Archive,
  spam: ShieldAlert,
  trash: Trash2,
};
const firstInboxes = (signal: AbortSignal) => loadInboxes("", signal);

export function MailWorkspace({
  user,
  configure,
}: {
  user: User;
  configure: () => void;
}) {
  const t = useTranslations("Mail");
  const [navigationOpen, setNavigationOpen] = useState(false);
  const layout = useMailLayout();
  const query = useSearchParams();
  const selected = query.get("inbox");
  const requestedFolder = query.get("folder");
  const folder = mailViews.includes(requestedFolder as Folder)
    ? (requestedFolder as Folder)
    : "inbox";
  const thread = query.get("thread");
  const requestedDraft = query.get("draft");
  const draftID =
    requestedDraft && uuid(requestedDraft) ? requestedDraft : null;
  const showDrafts = query.get("drafts") === "1";
  const requestedDraftInbox = query.get("draft_inbox");
  const draftInbox =
    requestedDraftInbox && uuid(requestedDraftInbox)
      ? requestedDraftInbox
      : selected;
  const composer = useRef<ComposerHandle>(null);
  const opening = useRef(false);
  const activeComposerHost = useRef(true);
  useEffect(() => {
    activeComposerHost.current = true;
    return () => {
      activeComposerHost.current = false;
    };
  }, []);
  const [initialDraft, setInitialDraft] = useState<{
    id: string;
    content: DraftContent;
  }>();
  const replaceDraft = useCallback(
    (inbox: string, draft: string, initial?: DraftContent) => {
      if (!activeComposerHost.current) return;
      setInitialDraft(initial ? { id: draft, content: initial } : undefined);
      if (initial)
        writeRecovery({
          owner: user.id,
          inbox,
          id: draft,
          version: "0",
          content: initial,
          updatedAt: new Date().toISOString(),
        });
      navigateMail({ draft, draft_inbox: inbox });
    },
    [user.id],
  );
  const openDraft = useCallback(
    async (inbox: string, draft?: string, initial?: DraftContent) => {
      if (opening.current) return;
      if (draftID && (!draft || (draft === draftID && inbox === draftInbox))) {
        composer.current?.reveal();
        return;
      }
      opening.current = true;
      try {
        if (
          draftID &&
          composer.current &&
          !(await composer.current.prepareReplacement())
        )
          return;
        if (
          draftID &&
          new URLSearchParams(window.location.search).get("draft") !== draftID
        )
          return;
        replaceDraft(inbox, draft ?? crypto.randomUUID(), initial);
      } finally {
        opening.current = false;
      }
    },
    [draftID, draftInbox, replaceDraft],
  );
  useEffect(() => {
    if (draftID && draftInbox && !requestedDraftInbox)
      navigateMail({ draft_inbox: draftInbox }, true);
  }, [draftID, draftInbox, requestedDraftInbox]);

  const accounts = useResource("inboxes", firstInboxes);
  const [extra, setExtra] = useState<{ items: Inbox[]; cursor?: string }>();
  const [personal, setPersonal] = useState<{ items: Inbox[]; shown: number }>();
  const [moreError, setMoreError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  const reloadAccounts = accounts.refresh;
  const accountGeneration = useRef(0);
  useEffect(() => {
    function changed(event: Event) {
      if ((event as CustomEvent<string>).detail !== user.id) return;
      accountGeneration.current++;
      setPersonal(undefined);
      setExtra(undefined);
      setMoreError(null);
      void reloadAccounts();
    }
    window.addEventListener(navigationChanged, changed);
    return () => window.removeEventListener(navigationChanged, changed);
  }, [user.id, reloadAccounts]);
  const [unreadCounts, setUnreadCounts] = useState<
    Record<string, number | undefined>
  >({});
  const rememberUnread = useCallback(
    (id: string, count: number | undefined) => {
      setUnreadCounts((current) =>
        current[id] === count ? current : { ...current, [id]: count },
      );
    },
    [],
  );
  const items = useMemo(
    () =>
      personal
        ? personal.items.slice(0, personal.shown)
        : [...(accounts.data?.items ?? []), ...(extra?.items ?? [])],
    [personal, accounts.data?.items, extra?.items],
  );
  const cursor = personal
    ? personal.shown < personal.items.length
      ? personal.items[personal.shown - 1]?.id
      : undefined
    : extra
      ? extra.cursor
      : accounts.data?.next_cursor;
  useEffect(() => {
    if (!selected && accounts.data?.items[0])
      navigateMail(
        { inbox: accounts.data.items[0].id, folder: "inbox", thread: null },
        true,
      );
  }, [selected, accounts.data]);
  async function more() {
    if (personal) {
      setPersonal({
        ...personal,
        shown: Math.min(personal.items.length, personal.shown + 50),
      });
      return;
    }
    if (!cursor || pending) return;
    const generation = accountGeneration.current;
    setPending(true);
    setMoreError(null);
    try {
      const next = await loadInboxes(cursor);
      if (generation !== accountGeneration.current) return;
      setExtra((current) => ({
        items: [...(current?.items ?? []), ...next.items],
        cursor: next.next_cursor,
      }));
    } catch (e) {
      if (generation !== accountGeneration.current) return;
      setMoreError(leaveOnExpired(e));
      setNavigationOpen(false);
    } finally {
      setPending(false);
    }
  }
  const accountsPanel = (unread?: number | null) => (
    <aside className={styles.accounts} aria-label={t("accounts")}>
      <h1>{t("title")}</h1>
      <h2>{t("accounts")}</h2>
      <InboxRail
        owner={user.id}
        items={items}
        selected={selected}
        unread={unread}
        unreadCounts={unreadCounts}
        rememberUnread={rememberUnread}
        onSaved={(all) => {
          accountGeneration.current++;
          setPersonal({
            items: all,
            shown: Math.min(all.length, items.length),
          });
          setMoreError(null);
        }}
        onDenied={() => {
          accountGeneration.current++;
          setPersonal(undefined);
          setExtra(undefined);
          accounts.reload();
        }}
      />
      <div className={styles.accountActions}>
        {cursor && (
          <button
            className={styles.railAction}
            aria-label={pending ? t("loading") : t("moreAccounts")}
            title={t("moreAccounts")}
            disabled={pending}
            onClick={more}
          >
            <Plus size={18} aria-hidden="true" />
          </button>
        )}
        <button
          className={styles.railAction}
          aria-label={t("manageAccounts")}
          title={t("manageAccounts")}
          onClick={configure}
        >
          <Settings size={18} aria-hidden="true" />
        </button>
      </div>
      <span className={styles.profile} title={user.name}>
        {user.name.slice(0, 2).toUpperCase()}
      </span>
    </aside>
  );
  const navigation = (folderPanel: ReactNode, unread?: number | null) => (
    <MailNavigation
      open={navigationOpen}
      close={() => setNavigationOpen(false)}
    >
      {accountsPanel(unread)}
      {folderPanel}
    </MailNavigation>
  );
  const menu = (
    <button
      className={styles.mobileMenu}
      aria-label={t("openNavigation")}
      aria-expanded={navigationOpen}
      onClick={() => setNavigationOpen(true)}
    >
      <Menu size={19} aria-hidden="true" />
    </button>
  );
  const accountFeedback = Boolean(
    (selected && (accounts.loading || accounts.error)) || moreError,
  );
  return (
    <div
      className={styles.workspace}
      data-reading={Boolean(thread)}
      data-account-feedback={accountFeedback}
    >
      {accountFeedback && (
        <div className={styles.accountFeedback}>
          {selected && accounts.loading && (
            <p role="status">{t("loadingAccounts")}</p>
          )}
          {selected && accounts.error && (
            <LoadError error={accounts.error} retry={accounts.reload} />
          )}
          {moreError && <LoadError error={moreError} retry={more} />}
        </div>
      )}
      {selected ? (
        <AccountMail
          owner={user.id}
          openDraft={openDraft}
          draftListRevision={draftID}
          showDrafts={showDrafts}
          inbox={items.find((inbox) => inbox.id === selected)}
          id={selected}
          folder={folder}
          selectedThread={thread}
          layout={layout}
          navigation={navigation}
          menu={menu}
        />
      ) : (
        <>
          {navigation(null)}
          <section className={styles.welcome}>
            {menu}
            <InboxIcon size={32} aria-hidden="true" />
            <h2>{t("chooseAccount")}</h2>
            {accounts.loading ? (
              <p role="status">{t("loadingAccounts")}</p>
            ) : accounts.error ? (
              <LoadError error={accounts.error} retry={accounts.reload} />
            ) : (
              <p>
                {t(items.length === 0 ? "noAccounts" : "chooseAccountHelp")}
              </p>
            )}
          </section>
        </>
      )}
      {draftID && draftInbox && (
        <Composer
          key={`${draftInbox}:${draftID}`}
          ref={composer}
          owner={user.id}
          inbox={draftInbox}
          draftID={draftID}
          initial={
            initialDraft?.id === draftID ? initialDraft.content : undefined
          }
          inboxes={items}
          hasMore={!!cursor}
          loadMore={more}
          loadingMore={pending}
          onOpen={(draft, inbox) => replaceDraft(inbox, draft)}
          close={() => {
            if (
              activeComposerHost.current &&
              new URLSearchParams(window.location.search).get("draft") ===
                draftID
            )
              navigateMail({ draft: null, draft_inbox: null });
          }}
        />
      )}
    </div>
  );
}

function AccountMail({
  owner,
  openDraft,
  draftListRevision,
  showDrafts,
  inbox: knownInbox,
  id,
  folder,
  selectedThread,
  layout,
  navigation,
  menu,
}: {
  owner: string;
  draftListRevision: string | null;
  openDraft: (
    inbox: string,
    draft?: string,
    initial?: DraftContent,
  ) => Promise<void>;
  showDrafts: boolean;
  inbox?: Inbox;
  id: string;
  folder: Folder;
  selectedThread: string | null;
  layout: MailLayout;
  navigation: (folders: ReactNode, unread?: number | null) => ReactNode;
  menu: ReactNode;
}) {
  const t = useTranslations("Mail");
  const load = useCallback(async () => {
    const [inbox, status] = await Promise.all([loadInbox(id), loadStatus(id)]);
    return { inbox, status };
  }, [id]);
  const resource = useResource(id, load);
  const [accessFailure, setAccessFailure] = useState<{
    id: string;
    error: APIError | null;
  }>({ id, error: null });
  if (accessFailure.id !== id) setAccessFailure({ id, error: null });
  const error = accessFailure.id === id ? accessFailure.error : null;
  const denied = !!error;
  const [revision, setRevision] = useState(0);
  const status = resource.data?.status;
  const heading = useRef<HTMLHeadingElement>(null);
  const reply = useCallback(
    (message: Message) => {
      void openDraft(id, crypto.randomUUID(), {
        ...emptyDraft(),
        to_input: replyRecipients(message.reply_to, message.from),
        subject: replySubject(message.subject),
        reply_message_id: message.id,
      });
    },
    [id, openDraft],
  );
  const currentInbox = resource.data?.inbox ?? knownInbox;
  const canDraft =
    !denied &&
    !resource.error &&
    (status?.capabilities.can_manage_drafts ?? currentInbox?.can_send) === true;
  const folderPanel = currentInbox ? (
    <InboxFolders
      inbox={currentInbox}
      folder={folder}
      status={status}
      heading={heading}
      compose={canDraft ? () => void openDraft(id) : undefined}
      drafts={
        canDraft ? () => navigateMail({ drafts: "1", thread: null }) : undefined
      }
      viewingDrafts={showDrafts}
    />
  ) : null;
  const refreshStatus = resource.refresh;
  const changed = useCallback(() => {
    void refreshStatus();
    setRevision((value) => value + 1);
  }, [refreshStatus]);
  const unavailable = useCallback(() => {
    setAccessFailure({
      id,
      error: new APIError("Mail access changed.", 403, {}, "forbidden"),
    });
  }, [id]);
  useMailEvents(
    id,
    !!status && !denied && !resource.error,
    changed,
    unavailable,
  );
  useEffect(() => {
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") void refreshStatus();
    }, 15000);
    return () => clearInterval(timer);
  }, [refreshStatus]);

  useEffect(() => {
    if (
      window.matchMedia("(max-width: 759px)").matches &&
      document.querySelector('[data-mobile-selecting="true"]')
    )
      return;
    if (!new URLSearchParams(window.location.search).get("thread"))
      (window.matchMedia("(max-width: 759px)").matches
        ? document.querySelector<HTMLElement>("[data-list-heading]")
        : heading.current
      )?.focus({ preventScroll: true });
  }, [id, folder, resource.loading]);
  if (denied)
    return (
      <>
        {navigation(null, null)}
        <section className={styles.unavailable}>
          {menu}
          <LoadError
            error={error}
            retry={() => {
              setAccessFailure({ id, error: null });
              resource.reload();
            }}
          />
        </section>
      </>
    );
  if (resource.loading)
    return (
      <>
        {navigation(folderPanel)}
        <section className={styles.unavailable}>
          {menu}
          <p role="status">{t("loadingAccount")}</p>
        </section>
      </>
    );
  if (resource.error || !status || !resource.data)
    return (
      <>
        {navigation(
          null,
          resource.error && [401, 403, 404].includes(resource.error.status)
            ? null
            : undefined,
        )}
        <section className={styles.unavailable}>
          {menu}
          <LoadError error={resource.error} retry={resource.reload} />
        </section>
      </>
    );
  return (
    <>
      {navigation(folderPanel, status.unread_messages)}
      <Conversations
        key={`${id}:${folder}`}
        id={id}
        revision={revision}
        folder={folder}
        selected={selectedThread}
        layout={layout}
        onReadChanged={refreshStatus}
        status={status}
        history={status.history_state}
        canRead={
          status.capabilities.can_change_read_state ??
          status.capabilities.can_change_own_read_state
        }
        canFavorite={status.capabilities.can_change_shared_state === true}
        owner={owner}
        canDraft={canDraft}
        draftListRevision={draftListRevision}
        showDrafts={showDrafts}
        openDraft={(draft) => void openDraft(id, draft)}
        onReply={reply}
        menu={menu}
        deny={(failure) => {
          setAccessFailure({ id, error: failure });
        }}
      />
    </>
  );
}

function InboxFolders({
  inbox,
  folder,
  heading,
  status,
  compose,
  drafts,
  viewingDrafts,
}: {
  inbox: Inbox;
  folder: Folder;
  heading: RefObject<HTMLHeadingElement | null>;
  status?: MailStatus;
  compose?: () => void;
  drafts?: () => void;
  viewingDrafts?: boolean;
}) {
  const t = useTranslations("Mail");
  const composeText = useTranslations("Compose");
  const draftText = useTranslations("Drafts");
  const locale = useLocale();
  const [copyResult, setCopyResult] = useState<{
    address: string;
    failed: boolean;
  } | null>(null);
  const copyIcon = useRef<SVGSVGElement>(null);
  const checkIcon = useRef<SVGSVGElement>(null);
  const copyAnimations = useRef<Animation[]>([]);
  const copyRequest = useRef(0);
  useEffect(
    () => () => {
      copyRequest.current++;
      copyAnimations.current.forEach((animation) => animation.cancel());
    },
    [inbox.address],
  );
  const at = inbox.address.lastIndexOf("@");
  const local = at < 0 ? inbox.address : inbox.address.slice(0, at);
  const domain = at < 0 ? "" : inbox.address.slice(at);
  const title =
    inbox.name && inbox.name.toLowerCase() !== inbox.address.toLowerCase()
      ? inbox.name
      : local;
  const named = title.toLowerCase() !== local.toLowerCase();
  return (
    <aside className={styles.folders} aria-label={t("folders")}>
      <div className={styles.folderHeading}>
        <h2 ref={heading} tabIndex={-1} aria-label={title}>
          <button
            type="button"
            className={styles.mailboxIdentity}
            title={t("copyAddress", { address: inbox.address })}
            aria-label={t("copyAddress", { address: inbox.address })}
            onClick={async () => {
              const request = ++copyRequest.current;
              copyAnimations.current.forEach((animation) => animation.cancel());
              copyAnimations.current = [];
              setCopyResult(null);
              try {
                await navigator.clipboard.writeText(inbox.address);
                if (request !== copyRequest.current) return;
                setCopyResult({ address: inbox.address, failed: false });
                const reduced = window.matchMedia(
                  "(prefers-reduced-motion: reduce)",
                ).matches;
                const options = { duration: 1100, easing: "linear" };
                const fade = copyIcon.current?.animate(
                  [
                    { opacity: 0.55, offset: 0 },
                    { opacity: 0, offset: 0.1 },
                    { opacity: 0, offset: 0.8 },
                    { opacity: 0.55, offset: 1 },
                  ],
                  options,
                );
                const check = checkIcon.current?.animate(
                  [
                    {
                      opacity: 0,
                      transform: reduced ? "none" : "scale(.65)",
                      offset: 0,
                      easing: "cubic-bezier(0.16, 1, 0.3, 1)",
                    },
                    { opacity: 1, transform: "none", offset: 0.2 },
                    { opacity: 1, offset: 0.8 },
                    { opacity: 0, offset: 1 },
                  ],
                  options,
                );
                copyAnimations.current = [fade, check].filter(
                  (animation): animation is Animation => !!animation,
                );
              } catch {
                if (request !== copyRequest.current) return;
                setCopyResult({ address: inbox.address, failed: true });
              }
            }}
          >
            <span className={styles.mailboxName}>{title}</span>
            <span className={styles.mailboxAddress} aria-hidden="true">
              {named && <span>{local}</span>}
              {domain && <span>{domain}</span>}
            </span>
            <span className={styles.copyIndicator} aria-hidden="true">
              <Copy ref={copyIcon} size={16} className={styles.copyIcon} />
              <Check ref={checkIcon} size={16} className={styles.copyCheck} />
            </span>
          </button>
        </h2>
        <p className={styles.copyFeedback} role="alert">
          {copyResult?.address === inbox.address &&
            copyResult.failed &&
            t("addressCopyFailed")}
        </p>
        <span className={styles.copyAnnouncement} role="status">
          {copyResult?.address === inbox.address &&
            !copyResult.failed &&
            t("addressCopied")}
        </span>
        {compose && (
          <button
            className={`primary-button ${styles.sidebarCompose}`}
            data-nav-choice
            data-compose-trigger
            onClick={compose}
          >
            <SquarePen size={16} aria-hidden="true" />
            {composeText("title")}
          </button>
        )}
      </div>
      <nav aria-label={t("folders")} className={styles.folderList}>
        {drafts && (
          <button
            data-nav-choice
            aria-label={draftText("title")}
            aria-current={viewingDrafts ? "page" : undefined}
            onClick={drafts}
          >
            <SquarePen size={18} aria-hidden="true" />
            <span className={styles.folderLabel}>{draftText("title")}</span>
          </button>
        )}
        {mailViews.map((value) => {
          const Icon = icons[value];
          const count =
            value === "favorites"
              ? status?.favorite_messages
              : status?.folders.find((entry) => entry.folder === value)
                  ?.total_messages;
          const description = `folder-count-${inbox.id}-${value}`;
          return (
            <button
              key={value}
              data-nav-choice
              aria-label={t(`foldersNames.${value}`)}
              aria-current={
                !viewingDrafts && value === folder ? "page" : undefined
              }
              aria-describedby={count !== undefined ? description : undefined}
              onClick={() => navigateMail({ folder: value, thread: null })}
            >
              <Icon size={18} aria-hidden="true" />
              <span className={styles.folderLabel}>
                {t(`foldersNames.${value}`)}
              </span>
              {count !== undefined && (
                <>
                  <span className={styles.folderCount} aria-hidden="true">
                    {count.toLocaleString(locale)}
                  </span>
                  <span id={description} className="sr-only">
                    {t("messages", { count })}
                  </span>
                </>
              )}
            </button>
          );
        })}
      </nav>
    </aside>
  );
}

function Conversations(props: {
  id: string;
  revision: number;
  onReadChanged: () => void;
  folder: Folder;
  selected: string | null;
  layout: MailLayout;
  history: string;
  status: MailStatus;
  canRead: boolean;
  canFavorite: boolean;
  owner: string;
  canDraft: boolean;
  draftListRevision: string | null;
  showDrafts: boolean;
  openDraft: (id: string) => void;
  onReply: (message: Message) => void;
  menu: ReactNode;
  deny: (error: APIError) => void;
}) {
  const [search, setSearch] = useState<SearchInput | null>(null);
  return (
    <div className={styles.searchWorkspace}>
      {props.canDraft && props.showDrafts ? (
        <DraftList
          key={props.id}
          owner={props.owner}
          inbox={props.id}
          menu={props.menu}
          refreshToken={props.draftListRevision}
          open={props.openDraft}
        />
      ) : (
        <>
          <SearchControls
            active={!!search}
            submit={(input) => {
              setSearch(input && folderForSearch(props.folder, input));
              navigateMail({ thread: null });
            }}
          />
          <ConversationResults
            {...props}
            search={search}
            onReply={props.canDraft ? props.onReply : undefined}
            key={JSON.stringify(search)}
          />
        </>
      )}
    </div>
  );
}

function folderForSearch(folder: Folder, input: SearchInput): SearchInput {
  return folder === "favorites" && !input.folder
    ? { ...input, folder: "favorites" }
    : input;
}

function ConversationResults({
  search,
  id,
  revision,
  onReadChanged,
  folder,
  selected,
  layout,
  history,
  status,
  canRead,
  canFavorite,
  onReply,
  deny,
  menu,
}: {
  search: SearchInput | null;
  id: string;
  revision: number;
  onReadChanged: () => void;
  folder: Folder;
  selected: string | null;
  layout: MailLayout;
  history: string;
  status: MailStatus;
  canRead: boolean;
  canFavorite: boolean;
  onReply?: (message: Message) => void;
  menu: ReactNode;
  deny: (error: APIError) => void;
}) {
  const t = useTranslations("Mail");
  const locale = useLocale();
  const formatMessageDate = useMessageDate();
  const mobile = useMobileMail();
  type ResultPage = ThreadPage & { search?: SearchPage };
  const fetchPage = useCallback(
    async (cursor = "", signal?: AbortSignal): Promise<ResultPage> => {
      if (!search) return loadThreads(id, folder, cursor);
      const result = await loadSearch(id, search, cursor, signal);
      return {
        items: result.items.map((hit) => hit.thread),
        next_cursor: result.next_cursor,
        history_state: result.history_state,
        total_threads: result.total_threads,
        list_revision: "0",
        search: result,
      };
    },
    [id, folder, search],
  );
  const load = useCallback(
    (signal: AbortSignal) => fetchPage("", signal),
    [fetchPage],
  );
  const page = useResource(`${id}:${folder}:${JSON.stringify(search)}`, load);
  const [extra, setExtra] = useState<{
    data: ResultPage;
    path: { cursor: string; offset: number }[];
  }>();
  const displayed = extra?.data ?? page.data;
  const hits = displayed?.search?.items ?? [];
  const [checked, setChecked] = useState<Set<string>>(new Set());
  const [mobileSelection, setMobileSelection] = useState(false);
  const selecting = mobileSelection || checked.size > 0;
  const selectionOrigin = useRef<HTMLElement | null>(null);
  const [readPending, setReadPending] = useState(false);
  const restoreReadingFocus = useRef(false);
  const [readError, setReadError] = useState<APIError | null>(null);
  const [rowPlacementFailure, setRowPlacementFailure] = useState<{
    subject: string;
    retry: () => void;
  } | null>(null);
  const focusAfterPlacement = useRef(false);
  const [manualUnread, setManualUnread] = useState<Set<string>>(new Set());
  const [readerRevisions, setReaderRevisions] = useState<
    Record<string, number>
  >({});
  const readingWrite = useRef<AbortController | null>(null);
  const lastReadingWrite = useRef<BulkReadInput | null>(null);
  useEffect(() => () => readingWrite.current?.abort(), []);
  const selectionMenu = useRef<HTMLDivElement>(null);
  const selectionTrigger = useRef<HTMLButtonElement>(null);
  const markAllDialog = useRef<HTMLDialogElement>(null);
  const markAllButton = useRef<HTMLButtonElement>(null);
  const markAllTitle = useId();
  const markAllDescription = useId();
  const continuation = useRef<AbortController | null>(null);
  useEffect(() => () => continuation.current?.abort(), []);
  useEffect(() => {
    if (page.error && [401, 403, 404].includes(page.error.status))
      deny(page.error);
  }, [page.error, deny]);
  const refreshPage = page.refresh;
  useEffect(() => {
    // Split view keeps its list live independently of the reader snapshot.
    // Rows, search and continuation pages retain the existing snapshot rules.
    if (
      revision &&
      !page.loading &&
      (layout === "split" || !selected) &&
      !extra &&
      !search
    )
      void refreshPage();
  }, [revision, page.loading, layout, selected, extra, search, refreshPage]);
  useEffect(() => {
    if ((layout === "rows" && selected) || extra || search) return;
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") void refreshPage();
    }, 15000);
    return () => clearInterval(timer);
  }, [layout, selected, extra, search, refreshPage]);
  const [error, setError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  const [updated, setUpdated] = useState<Record<string, Thread>>({});
  const update = useCallback(
    (thread: Thread) => {
      setUpdated((current) =>
        BigInt(current[thread.id]?.read_version ?? "0") >
        BigInt(thread.read_version ?? "0")
          ? current
          : { ...current, [thread.id]: thread },
      );
      onReadChanged();
    },
    [onReadChanged],
  );
  const [favorites, setFavorites] = useState<{
    messages: Record<string, boolean>;
    messageRevisions: Record<string, string>;
    threads: Record<string, { message: string | null; revision: string }>;
  }>({ messages: {}, messageRevisions: {}, threads: {} });
  const favoriteSaved = useCallback(
    (result: FavoriteResult) => {
      void onReadChanged();
      setFavorites((current) => ({
        messages:
          BigInt(current.messageRevisions[result.message_id] ?? "0") >
          BigInt(result.list_revision)
            ? current.messages
            : { ...current.messages, [result.message_id]: result.is_favorite },
        messageRevisions: {
          ...current.messageRevisions,
          [result.message_id]:
            BigInt(current.messageRevisions[result.message_id] ?? "0") >
            BigInt(result.list_revision)
              ? current.messageRevisions[result.message_id]
              : result.list_revision,
        },
        threads:
          BigInt(current.threads[result.thread.id]?.revision ?? "0") >
          BigInt(result.list_revision)
            ? current.threads
            : {
                ...current.threads,
                [result.thread.id]: {
                  message: result.thread.favorite_message_id ?? null,
                  revision: result.list_revision,
                },
              },
      }));
    },
    [onReadChanged],
  );
  const list = useRef<HTMLDivElement>(null);
  function toggleRow(id: string, value?: boolean) {
    setMobileSelection(false);
    setChecked((current) => {
      const next = new Set(current);
      if (value ?? !next.has(id)) next.add(id);
      else next.delete(id);
      return next;
    });
  }
  function exitSelection() {
    setMobileSelection(false);
    setChecked(new Set());
    selectionMenu.current?.hidePopover();
    requestAnimationFrame(() => {
      const target = selectionOrigin.current;
      if (target?.isConnected) target.focus({ preventScroll: true });
      else list.current?.querySelector<HTMLElement>("[data-thread]")?.focus();
    });
  }
  const longPress = useRowLongPress(
    mobile,
    pending || page.loading || readPending,
    (rowID) => {
      selectionOrigin.current =
        list.current?.querySelector<HTMLElement>(
          `[data-thread="${CSS.escape(rowID)}"]`,
        ) ?? null;
      toggleRow(rowID, true);
    },
  );
  const previous = useRef<string | null>(null);
  const rows = (displayed?.items ?? [])
    .map((row) => {
      const local = updated[row.id];
      const current = {
        ...(local &&
        local.message_count >= row.message_count &&
        BigInt(local.read_version ?? "0") >= BigInt(row.read_version ?? "0")
          ? local
          : row),
        latest_message_id: row.latest_message_id,
        favorite_message_id:
          favorites.threads[row.id] &&
          BigInt(favorites.threads[row.id].revision) >
            BigInt(displayed?.list_revision ?? "0")
            ? favorites.threads[row.id].message
            : row.favorite_message_id,
      };
      const hit = hits.find((h) => h.thread.id === row.id);
      return {
        ...current,
        ...(hit
          ? {
              subject: hit.subject,
              latest_sender: hit.sender,
              preview: hit.excerpt,
              last_activity_at: hit.occurred_at,
            }
          : {}),
        avatarMessageID: hit?.message_id ?? current.latest_message_id,
        starMessageID:
          hit?.message_id ??
          current.favorite_message_id ??
          current.latest_message_id,
        starMarked: hit
          ? (favorites.messages[hit.message_id] ?? hit.is_favorite === true)
          : !!current.favorite_message_id,
      };
    })
    .filter(
      (row) =>
        folder !== "favorites" || !!search || row.favorite_message_id !== null,
    );
  const cursor = displayed?.next_cursor;
  const offset = extra?.path.at(-1)?.offset ?? 0;
  const selectedRows = rows.filter((row) => checked.has(row.id));
  const allSelectedRead = selectedRows.every((row) => !row.has_unread);
  useEffect(() => {
    if (!mobile || !selectedRows.length) {
      restoreReadingFocus.current = false;
      return;
    }
    if (readPending || !restoreReadingFocus.current) return;
    restoreReadingFocus.current = false;
    const action = Array.from(
      list.current
        ?.closest("section")
        ?.querySelectorAll<HTMLButtonElement>("[data-selected-read]") ?? [],
    ).find((button) => button.getClientRects().length > 0);
    action?.focus({ preventScroll: true });
  }, [mobile, readPending, allSelectedRead, selectedRows.length]);
  const allChecked = rows.length > 0 && selectedRows.length === rows.length;
  const total = displayed?.total_threads;
  const formatCount = (value: number) =>
    new Intl.NumberFormat(locale).format(value);
  const range = {
    start: formatCount(rows.length ? offset + 1 : 0),
    end: formatCount(offset + rows.length),
    total: total === undefined ? "" : formatCount(total),
  };
  const activeThread =
    selected ?? (layout === "split" ? (rows[0]?.id ?? null) : null);
  const chosen = rows.find((row) => row.id === activeThread);
  useEffect(() => {
    // Automatic defaults replace history; explicit choices create entries.
    // Check the current URL because native history updates before router props.
    const current = new URLSearchParams(window.location.search);
    if (
      layout === "split" &&
      !selected &&
      page.data?.items[0] &&
      !current.get("thread") &&
      current.get("inbox") === id &&
      (current.get("folder") || "inbox") === folder
    ) {
      navigateMail({ thread: page.data.items[0].id }, true);
    }
  }, [layout, selected, page.data, id, folder]);
  useEffect(() => {
    if (layout === "rows" && !selected && previous.current) {
      list.current
        ?.querySelector<HTMLButtonElement>(
          `[data-thread="${CSS.escape(previous.current)}"]`,
        )
        ?.focus();
    }
    previous.current = selected;
  }, [layout, selected]);
  function focusList() {
    list.current
      ?.querySelector<HTMLButtonElement>(
        `[data-thread="${CSS.escape(activeThread ?? "")}"]`,
      )
      ?.focus({ preventScroll: true });
  }
  const check = useInboxCheck(
    id,
    search ? undefined : status,
    onReadChanged,
    refreshPage,
    deny,
  );
  function refreshExplicitly() {
    reload();
    onReadChanged();
    void check.start();
  }
  function reload() {
    setRowPlacementFailure(null);
    setExtra(undefined);
    continuation.current?.abort();
    setChecked(new Set());
    setMobileSelection(false);
    setPending(false);
    setError(null);
    setUpdated({});
    setReadError(null);
    page.reload();
  }
  async function changeReading(input: BulkReadInput) {
    if (!canRead || readingWrite.current) return;
    restoreReadingFocus.current = mobile && selectedRows.length > 0;
    const controller = new AbortController();
    readingWrite.current = controller;
    lastReadingWrite.current = input;
    setReadPending(true);
    setReadError(null);
    const current = () => {
      const query = new URLSearchParams(window.location.search);
      return (
        window.location.pathname === "/" &&
        query.get("inbox") === id &&
        (query.get("folder") || "inbox") === folder
      );
    };
    try {
      const result = await saveSharedReading(
        id,
        input,
        controller.signal,
        current,
      );
      if (controller.signal.aborted || !current()) return;
      const affectsReader =
        activeThread &&
        (!input.thread_ids || input.thread_ids.includes(activeThread));
      if (affectsReader) {
        setManualUnread((current) => {
          const next = new Set(current);
          if (input.is_read) next.delete(activeThread);
          else next.add(activeThread);
          return next;
        });
        setReaderRevisions((current) => ({
          ...current,
          [activeThread]: (current[activeThread] ?? 0) + 1,
        }));
      }
      if (input.folder) reload();
      else for (const thread of result.threads) update(thread);
      onReadChanged();
    } catch (e) {
      if (controller.signal.aborted || !current()) return;
      const failure = leaveOnExpired(e);
      if ([401, 403, 404].includes(failure.status)) deny(failure);
      else setReadError(failure);
    } finally {
      if (readingWrite.current === controller) {
        readingWrite.current = null;
        if (!controller.signal.aborted) setReadPending(false);
      }
    }
  }
  function placementSaved(result: PlacementResult, restoreRowFocus = false) {
    focusAfterPlacement.current =
      mobile ||
      restoreRowFocus ||
      !!document.activeElement?.closest("[data-thread-row]");
    if (result.threads.some((thread) => thread.id === activeThread))
      navigateMail({ thread: null }, true);
    reload();
    onReadChanged();
  }
  useEffect(() => {
    if (!page.loading && focusAfterPlacement.current) {
      focusAfterPlacement.current = false;
      const target =
        list.current?.querySelector<HTMLElement>("[data-thread]") ??
        document.querySelector<HTMLElement>("[data-list-heading]");
      target?.focus({ preventScroll: true });
    }
  }, [page.loading]);
  async function turnPage(direction: "previous" | "next") {
    if (pending || page.loading || readPending) return;
    const path = extra?.path ?? [{ cursor: "", offset: 0 }];
    if (direction === "next" && !cursor) return;
    if (direction === "previous" && path.length === 1) return;
    const nextPath =
      direction === "next"
        ? [
            ...path,
            {
              cursor: cursor!,
              offset: offset + (displayed?.items.length ?? 0),
            },
          ]
        : path.slice(0, -1);
    if (nextPath.length === 1) {
      reload();
      if (layout === "split") navigateMail({ thread: null }, true);
      return;
    }
    setPending(true);
    setError(null);
    const controller = new AbortController();
    continuation.current = controller;
    try {
      const next = await fetchPage(nextPath.at(-1)!.cursor, controller.signal);
      if (controller.signal.aborted) return;
      setChecked(new Set());
      setMobileSelection(false);
      setExtra({ data: next, path: nextPath });
      if (layout === "split")
        navigateMail({ thread: next.items[0]?.id ?? null }, true);
      list.current?.scrollTo({ top: 0 });
    } catch (e) {
      if (controller.signal.aborted) return;
      const failure = leaveOnExpired(e);
      if ([401, 403, 404].includes(failure.status)) deny(failure);
      else {
        setError(failure);
        list.current?.scrollTo({ top: 0 });
      }
    } finally {
      if (!controller.signal.aborted) setPending(false);
    }
  }
  function selectRows(mode: "all" | "none" | "read" | "unread" | "starred") {
    setMobileSelection(false);
    setChecked(
      new Set(
        rows
          .filter(
            (row) =>
              mode === "all" ||
              (mode === "read" && !row.has_unread) ||
              (mode === "unread" && row.has_unread) ||
              (mode === "starred" && row.starMarked),
          )
          .map((row) => row.id),
      ),
    );
    selectionMenu.current?.hidePopover();
  }
  return (
    <FavoriteContext.Provider
      value={{
        canChange: canFavorite,
        messages: favorites.messages,
        saved: favoriteSaved,
        deny,
      }}
    >
      <div
        className={styles.conversations}
        data-layout={layout}
        data-reading={Boolean(activeThread)}
        data-mobile-selection-header={
          selecting && (layout === "split" || !activeThread)
        }
        onKeyDown={(event) => {
          if (mobile && selecting && event.key === "Escape") {
            event.preventDefault();
            exitSelection();
          }
        }}
      >
        <section
          className={styles.listPane}
          aria-label={t("conversations")}
          data-mobile-selecting={selecting}
          data-selection-all-read={allSelectedRead}
        >
          <h2 className="sr-only" data-list-heading tabIndex={-1}>
            {search ? t("search.results") : t(`foldersNames.${folder}`)}
          </h2>
          <div className={styles.listToolbar}>
            {menu}
            {mobile && (
              <>
                {selecting ? (
                  <>
                    <button
                      type="button"
                      className={styles.toolbarButton}
                      aria-label={t("selection.exit")}
                      onClick={exitSelection}
                    >
                      <ArrowLeft size={20} aria-hidden="true" />
                    </button>
                    <span
                      className={styles.mobileSelectionCount}
                      aria-hidden="true"
                    >
                      {formatCount(selectedRows.length)}
                    </span>
                  </>
                ) : (
                  <span className={styles.mobileFolderTitle} aria-hidden="true">
                    {search ? t("search.results") : t(`foldersNames.${folder}`)}
                  </span>
                )}
              </>
            )}
            <div className={styles.selectionControls}>
              <label
                className={styles.checkboxControl}
                title={t("selection.all")}
              >
                <input
                  type="checkbox"
                  aria-label={t("selection.all")}
                  checked={allChecked}
                  ref={(input) => {
                    if (input)
                      input.indeterminate =
                        selectedRows.length > 0 && !allChecked;
                  }}
                  disabled={!rows.length || pending || page.loading}
                  onChange={() => selectRows(allChecked ? "none" : "all")}
                />
              </label>
              <button
                className={styles.selectionToggle}
                ref={selectionTrigger}
                popoverTarget="mail-selection-menu"
                title={t("selection.options")}
                aria-label={t("selection.options")}
                disabled={
                  (!mobile && !rows.length) ||
                  pending ||
                  page.loading ||
                  readPending
                }
              >
                {mobile ? (
                  <EllipsisVertical size={20} aria-hidden="true" />
                ) : (
                  <ChevronDown size={12} aria-hidden="true" />
                )}
              </button>
              <div
                id="mail-selection-menu"
                popover="auto"
                ref={selectionMenu}
                className={styles.selectionMenu}
              >
                {mobile && !selecting && (
                  <button
                    disabled={!rows.length}
                    onClick={() => {
                      selectionOrigin.current = selectionTrigger.current;
                      setMobileSelection(true);
                      selectionMenu.current?.hidePopover();
                    }}
                  >
                    {t("selection.start")}
                  </button>
                )}
                {(["all", "none", "read", "unread", "starred"] as const).map(
                  (mode) => (
                    <button
                      key={mode}
                      disabled={!rows.length && mode !== "none"}
                      onClick={() => selectRows(mode)}
                    >
                      {t(`selection.${mode}`)}
                    </button>
                  ),
                )}
                {mobile && !selecting && (
                  <>
                    <button
                      disabled={
                        pending || page.loading || readPending || check.busy
                      }
                      onClick={() => {
                        selectionMenu.current?.hidePopover();
                        selectionTrigger.current?.focus();
                        refreshExplicitly();
                      }}
                    >
                      {t("pagination.refresh")}
                    </button>
                    {canRead && !search && (
                      <button
                        ref={markAllButton}
                        disabled={
                          pending || page.loading || readPending || !rows.length
                        }
                        onClick={() => {
                          selectionMenu.current?.hidePopover();
                          markAllDialog.current?.showModal();
                        }}
                      >
                        {t("readActions.all", {
                          folder: t(`foldersNames.${folder}`),
                        })}
                      </button>
                    )}
                  </>
                )}
              </div>
            </div>
            {!mobile && (
              <button
                className={styles.toolbarButton}
                data-list-refresh
                aria-label={t("pagination.refresh")}
                title={t("pagination.refresh")}
                disabled={pending || page.loading || readPending || check.busy}
                aria-busy={check.busy}
                onClick={refreshExplicitly}
              >
                <RefreshCw size={16} aria-hidden="true" />
              </button>
            )}
            {canRead && !search && selectedRows.length === 0 && (
              <>
                {!mobile && (
                  <button
                    ref={markAllButton}
                    className={styles.toolbarButton}
                    aria-label={t("readActions.all", {
                      folder: t(`foldersNames.${folder}`),
                    })}
                    title={t("readActions.all", {
                      folder: t(`foldersNames.${folder}`),
                    })}
                    disabled={
                      readPending || pending || page.loading || !rows.length
                    }
                    onClick={() => markAllDialog.current?.showModal()}
                  >
                    <MailCheck size={18} aria-hidden="true" />
                  </button>
                )}
                <dialog
                  ref={markAllDialog}
                  className={styles.readConfirmation}
                  aria-labelledby={markAllTitle}
                  aria-describedby={markAllDescription}
                  onClose={() =>
                    (mobile
                      ? selectionTrigger.current
                      : markAllButton.current
                    )?.focus()
                  }
                  onKeyDown={(event) => {
                    if (event.key !== "Tab") return;
                    const buttons =
                      event.currentTarget.querySelectorAll<HTMLButtonElement>(
                        "button",
                      );
                    const first = buttons[0],
                      last = buttons[buttons.length - 1];
                    if (
                      (!event.shiftKey && document.activeElement === last) ||
                      (event.shiftKey && document.activeElement === first)
                    ) {
                      event.preventDefault();
                      (event.shiftKey ? last : first)?.focus();
                    }
                  }}
                >
                  <h3 id={markAllTitle}>
                    {t("readActions.confirmTitle", {
                      folder: t(`foldersNames.${folder}`),
                    })}
                  </h3>
                  <p id={markAllDescription}>
                    {t("readActions.confirmDescription", {
                      folder: t(`foldersNames.${folder}`),
                    })}
                  </p>
                  <div className={styles.readConfirmationActions}>
                    <button
                      type="button"
                      onClick={() => markAllDialog.current?.close()}
                    >
                      {t("readActions.cancel")}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        markAllDialog.current?.close();
                        void changeReading({ is_read: true, folder });
                      }}
                    >
                      {t("readActions.confirm")}
                    </button>
                  </div>
                </dialog>
              </>
            )}
            {canFavorite &&
              selectedRows.length > 0 &&
              (selectedRows.every(
                (row) => row.folder === "inbox" || row.folder === "archive",
              ) ||
                selectedRows.every((row) => row.folder === "trash")) && (
                <PlacementButton
                  key={selectedRows.map((row) => row.id + row.folder).join(":")}
                  inbox={id}
                  threads={selectedRows.map((row) => row.id)}
                  folder={
                    selectedRows.every((row) => row.folder === "archive") ||
                    selectedRows.every((row) => row.folder === "trash")
                      ? "inbox"
                      : "archive"
                  }
                  selected
                  saved={placementSaved}
                  deny={deny}
                />
              )}
            {canFavorite &&
              selectedRows.some((row) => row.folder !== "trash") && (
                <PlacementButton
                  key={
                    "trash:" +
                    selectedRows.map((row) => row.id + row.folder).join(":")
                  }
                  inbox={id}
                  threads={selectedRows.map((row) => row.id)}
                  folder="trash"
                  selected
                  saved={placementSaved}
                  deny={deny}
                />
              )}
            {canRead && selectedRows.length > 0 && (
              <>
                <button
                  className={styles.toolbarButton}
                  data-selected-read="true"
                  aria-label={t("readActions.selectedRead")}
                  title={t("readActions.selectedRead")}
                  disabled={readPending || pending || page.loading}
                  onClick={() =>
                    void changeReading({
                      is_read: true,
                      thread_ids: selectedRows.map((row) => row.id),
                    })
                  }
                >
                  <MailOpen size={18} aria-hidden="true" />
                </button>
                <button
                  className={styles.toolbarButton}
                  data-selected-read="false"
                  aria-label={t("readActions.selectedUnread")}
                  title={t("readActions.selectedUnread")}
                  disabled={readPending || pending || page.loading}
                  onClick={() =>
                    void changeReading({
                      is_read: false,
                      thread_ids: selectedRows.map((row) => row.id),
                    })
                  }
                >
                  <Mail size={18} aria-hidden="true" />
                </button>
              </>
            )}
            {!mobile && selectedRows.length > 0 && (
              <span className={styles.selectionCount} role="status">
                {t("selection.count", { count: selectedRows.length })}
              </span>
            )}
            {!mobile && (
              <div
                className={styles.pagination}
                aria-label={t("pagination.label")}
              >
                <span
                  className={styles.pageRange}
                  role="status"
                  aria-live="polite"
                  title={t("pagination.conversations")}
                >
                  {page.loading
                    ? t("loading")
                    : displayed
                      ? t(
                          total === undefined
                            ? "pagination.rangeUnknown"
                            : "pagination.range",
                          range,
                        )
                      : null}
                </span>
                <button
                  className={styles.toolbarButton}
                  aria-label={t("pagination.previous")}
                  title={t("pagination.previous")}
                  disabled={
                    !extra ||
                    pending ||
                    page.loading ||
                    readPending ||
                    error?.code === "mail_cursor_stale"
                  }
                  onClick={() => void turnPage("previous")}
                >
                  <ChevronLeft size={18} aria-hidden="true" />
                </button>
                <button
                  className={styles.toolbarButton}
                  aria-label={t("pagination.next")}
                  title={t("pagination.next")}
                  disabled={
                    !cursor ||
                    pending ||
                    page.loading ||
                    readPending ||
                    error?.code === "mail_cursor_stale"
                  }
                  onClick={() => void turnPage("next")}
                >
                  <ChevronRight size={18} aria-hidden="true" />
                </button>
              </div>
            )}
          </div>
          {check.message && (
            <p className={styles.readFeedback} role="status" data-inbox-check>
              {check.message}
            </p>
          )}
          {mobile && selecting && (
            <p className={styles.mobileSelectionSummary} role="status">
              {t("selection.count", { count: selectedRows.length })}
            </p>
          )}
          <div
            className={styles.threadList}
            ref={list}
            aria-busy={pending || readPending}
          >
            {readPending && (
              <p className={styles.readFeedback} role="status">
                {t("readActions.saving")}
              </p>
            )}
            {readError && (
              <div className={styles.message} role="alert">
                <p>{t("readActions.failed")}</p>
                <button
                  className="secondary-button"
                  onClick={() => {
                    if (lastReadingWrite.current)
                      void changeReading(lastReadingWrite.current);
                  }}
                >
                  {t("retry")}
                </button>
              </div>
            )}
            {rowPlacementFailure && (
              <div className={styles.message} role="alert">
                <p>
                  {rowPlacementFailure.subject}: {t("placement.failed")}
                </p>
                <button
                  className="secondary-button"
                  onClick={rowPlacementFailure.retry}
                >
                  {t("retry")}
                </button>
              </div>
            )}
            {error && (
              <div className={styles.message}>
                <Feedback message={error} />
                {error.code === "mail_cursor_stale" && (
                  <button className="secondary-button" onClick={reload}>
                    {t("reloadList")}
                  </button>
                )}
              </div>
            )}
            {search && (
              <p className={styles.searchNotice}>
                {t("search.scopeNotice", {
                  folder: search.folder
                    ? t(`foldersNames.${search.folder as Folder}`)
                    : t("search.defaultScope"),
                })}
              </p>
            )}
            {displayed?.search && displayed.search.pending_messages > 0 && (
              <div className={styles.searchNotice} role="status">
                <p>
                  {t("search.indexing", {
                    count: displayed.search.pending_messages,
                  })}
                </p>
                {displayed.search.failed_messages > 0 && (
                  <p>
                    {(displayed.search.partial_messages ?? 0) > 0
                      ? t("search.partialIndex", {
                          count: displayed.search.partial_messages!,
                        })
                      : t("search.indexingFailed")}
                  </p>
                )}
                <button className="secondary-button" onClick={reload}>
                  {t("reloadList")}
                </button>
              </div>
            )}
            {displayed?.search?.history_state !== undefined &&
              displayed.search.history_state !== "complete" && (
                <p className={styles.searchNotice} role="status">
                  {t("search.partialHistory")}
                </p>
              )}
            {!search && folder !== "favorites" && (
              <CaptureList
                key={`${id}:${folder}`}
                inbox={id}
                folder={folder}
                revision={revision}
                deny={deny}
              />
            )}
            {page.loading && (
              <p className={styles.message} role="status">
                {t("loadingConversations")}
              </p>
            )}
            {page.error && (
              <div className={styles.message}>
                <LoadError error={page.error} retry={reload} />
              </div>
            )}
            {!page.loading && !page.error && rows.length === 0 && (
              <div className={styles.empty}>
                <InboxIcon size={28} aria-hidden="true" />
                <h3>
                  {search
                    ? t("search.empty")
                    : folder === "favorites"
                      ? t("favorites.empty")
                      : history === "complete"
                        ? t("emptyFolder")
                        : t("noHistory")}
                </h3>
                <p>
                  {search
                    ? t("search.emptyHelp")
                    : folder === "favorites"
                      ? t(
                          canFavorite
                            ? "favorites.emptyHelp"
                            : "favorites.emptyReadOnlyHelp",
                        )
                      : history === "complete"
                        ? t("emptyFolderHelp")
                        : t("noHistoryHelp")}
                </p>
              </div>
            )}
            {rows.map((row) => (
              <div
                key={row.id}
                className={styles.threadEntry}
                data-thread-row={row.id}
                data-has-row-actions={!mobile && (canFavorite || canRead)}
                data-unread={row.has_unread}
                data-checked={checked.has(row.id)}
              >
                <label className={styles.rowCheckbox}>
                  <input
                    type="checkbox"
                    checked={checked.has(row.id)}
                    disabled={pending || page.loading || readPending}
                    aria-label={t("selection.message", {
                      subject: row.subject || t("noSubject"),
                    })}
                    onChange={(event) => {
                      if (!selecting)
                        selectionOrigin.current = event.currentTarget;
                      toggleRow(row.id, event.target.checked);
                    }}
                  />
                  {mobile && (
                    <span className={styles.mobileAvatar}>
                      <SenderAvatar
                        list
                        sender={
                          addressDisplay(row.latest_sender).label ||
                          t("unknownSender")
                        }
                        src={senderAvatarPath(id, row.avatarMessageID)}
                        deny={deny}
                      />
                      {checked.has(row.id) && (
                        <span className={styles.mobileCheck} aria-hidden="true">
                          <Check size={20} />
                        </span>
                      )}
                    </span>
                  )}
                </label>
                {!mobile && row.starMessageID && (
                  <FavoriteButton
                    inbox={id}
                    thread={row.id}
                    live={!search}
                    message={row.starMessageID}
                    marked={row.starMarked}
                    subject={row.subject || t("noSubject")}
                  />
                )}
                <button
                  data-thread={row.id}
                  className={styles.thread}
                  data-unread={row.has_unread}
                  aria-current={row.id === activeThread ? "true" : undefined}
                  aria-pressed={
                    mobile && selecting ? checked.has(row.id) : undefined
                  }
                  aria-describedby={
                    mobile ? `mobile-message-time-${id}-${row.id}` : undefined
                  }
                  disabled={
                    readPending || (mobile && (pending || page.loading))
                  }
                  onPointerDown={(event) => longPress.start(event, row.id)}
                  onPointerMove={longPress.move}
                  onPointerUp={longPress.cancel}
                  onPointerCancel={longPress.cancel}
                  onPointerLeave={longPress.cancel}
                  onContextMenu={(event) => {
                    if (mobile) event.preventDefault();
                  }}
                  onClick={(event) => {
                    if (event.detail !== 0 && longPress.consume(row.id)) return;
                    if (mobile && selecting) {
                      toggleRow(row.id);
                      return;
                    }
                    setManualUnread((current) => {
                      const next = new Set(current);
                      next.delete(row.id);
                      return next;
                    });
                    navigateMail({ thread: row.id });
                  }}
                >
                  {!mobile && (
                    <SenderAvatar
                      list
                      sender={
                        addressDisplay(row.latest_sender).label ||
                        t("unknownSender")
                      }
                      src={senderAvatarPath(id, row.avatarMessageID)}
                      deny={deny}
                    />
                  )}
                  <span
                    className={styles.sender}
                    title={addressDisplay(row.latest_sender).full || undefined}
                  >
                    {addressDisplay(row.latest_sender).label ||
                      t("unknownSender")}
                  </span>
                  <span className={styles.summary}>
                    <strong>{row.subject || t("noSubject")}</strong>
                    <span className={styles.preview}>
                      {mobile ? "" : " — "}
                      {row.preview || t("noPreview")}
                    </span>
                  </span>
                  <span className={styles.threadFooter}>
                    <span
                      aria-label={t("messages", { count: row.message_count })}
                    >
                      {row.message_count}
                    </span>
                    {row.has_attachments && (
                      <Paperclip size={14} aria-label={t("attachments")} />
                    )}
                    {row.has_unread && (
                      <span className="sr-only">{t("unread")}</span>
                    )}
                  </span>
                  {!mobile && (
                    <time
                      className={styles.time}
                      dateTime={row.last_activity_at}
                    >
                      {formatMessageDate(row.last_activity_at)}
                    </time>
                  )}
                </button>
                {mobile && (
                  <div className={styles.mobileTrailing}>
                    <time
                      className={styles.time}
                      dateTime={row.last_activity_at}
                      id={`mobile-message-time-${id}-${row.id}`}
                    >
                      {formatMessageDate(row.last_activity_at)}
                    </time>
                    {row.starMessageID && (
                      <span className={styles.mobileFavorite}>
                        <FavoriteButton
                          inbox={id}
                          thread={row.id}
                          live={!search}
                          message={row.starMessageID}
                          marked={row.starMarked}
                          subject={row.subject || t("noSubject")}
                        />
                      </span>
                    )}
                  </div>
                )}
                {!mobile && (canFavorite || canRead) && (
                  <RowActions
                    inbox={id}
                    thread={row}
                    canOrganize={canFavorite}
                    canRead={canRead}
                    readPending={readPending}
                    read={(id, isRead) =>
                      changeReading({ is_read: isRead, thread_ids: [id] })
                    }
                    saved={placementSaved}
                    deny={deny}
                    started={() => setRowPlacementFailure(null)}
                    failed={(subject, retry) =>
                      setRowPlacementFailure({ subject, retry })
                    }
                  />
                )}
              </div>
            ))}
            {mobile && (cursor || extra) && (
              <div
                className={styles.mobilePagination}
                aria-label={t("pagination.label")}
              >
                <button
                  type="button"
                  className={styles.toolbarButton}
                  aria-label={t("pagination.previous")}
                  disabled={
                    !extra ||
                    pending ||
                    page.loading ||
                    readPending ||
                    error?.code === "mail_cursor_stale"
                  }
                  onClick={() => void turnPage("previous")}
                >
                  <ChevronLeft size={18} aria-hidden="true" />
                </button>
                <span role="status" className={styles.pageRange}>
                  {page.loading
                    ? t("loading")
                    : displayed
                      ? t(
                          total === undefined
                            ? "pagination.rangeUnknown"
                            : "pagination.range",
                          range,
                        )
                      : null}
                </span>
                <button
                  type="button"
                  className={styles.toolbarButton}
                  aria-label={t("pagination.next")}
                  disabled={
                    !cursor ||
                    pending ||
                    page.loading ||
                    readPending ||
                    error?.code === "mail_cursor_stale"
                  }
                  onClick={() => void turnPage("next")}
                >
                  <ChevronRight size={18} aria-hidden="true" />
                </button>
              </div>
            )}
          </div>
        </section>
        {activeThread && !(folder === "favorites" && page.loading) && (
          <section className={styles.reader} aria-label={t("reader")}>
            <div className={styles.readerToolbar}>
              <button
                className={styles.back}
                title={t("backToList")}
                aria-label={t("backToList")}
                onClick={() =>
                  layout === "rows"
                    ? navigateMail({ thread: null })
                    : focusList()
                }
              >
                <ArrowLeft size={16} aria-hidden="true" />
                <span className="sr-only">{t("backToList")}</span>
              </button>
              {canFavorite &&
                ["inbox", "archive", "trash"].includes(
                  (updated[activeThread] ?? chosen)?.folder ?? "",
                ) && (
                  <PlacementButton
                    key={
                      activeThread + (updated[activeThread] ?? chosen)?.folder
                    }
                    inbox={id}
                    threads={[activeThread]}
                    folder={
                      (updated[activeThread] ?? chosen)?.folder !== "inbox"
                        ? "inbox"
                        : "archive"
                    }
                    saved={placementSaved}
                    deny={deny}
                  />
                )}
              {canFavorite &&
                (updated[activeThread] ?? chosen) &&
                (updated[activeThread] ?? chosen)?.folder !== "trash" && (
                  <PlacementButton
                    key={
                      "trash:" +
                      activeThread +
                      (updated[activeThread] ?? chosen)?.folder
                    }
                    inbox={id}
                    threads={[activeThread]}
                    folder="trash"
                    saved={placementSaved}
                    deny={deny}
                  />
                )}
              {canRead && (
                <>
                  <button
                    className={styles.toolbarButton}
                    aria-label={t("readActions.markRead")}
                    title={t("readActions.markRead")}
                    disabled={readPending}
                    onClick={() =>
                      void changeReading({
                        is_read: true,
                        thread_ids: [activeThread],
                      })
                    }
                  >
                    <MailOpen size={18} aria-hidden="true" />
                  </button>
                  <button
                    className={styles.toolbarButton}
                    aria-label={t("readActions.markUnread")}
                    title={t("readActions.markUnread")}
                    disabled={readPending}
                    onClick={() =>
                      void changeReading({
                        is_read: false,
                        thread_ids: [activeThread],
                      })
                    }
                  >
                    <Mail size={18} aria-hidden="true" />
                  </button>
                </>
              )}
            </div>
            <div className={styles.readerContent}>
              {layout === "rows" && (
                <>
                  {readPending && (
                    <p className={styles.readFeedback} role="status">
                      {t("readActions.saving")}
                    </p>
                  )}
                  {readError && (
                    <div className={styles.message} role="alert">
                      <p>{t("readActions.failed")}</p>
                      <button
                        className="secondary-button"
                        onClick={() => {
                          if (lastReadingWrite.current)
                            void changeReading(lastReadingWrite.current);
                        }}
                      >
                        {t("retry")}
                      </button>
                    </div>
                  )}
                </>
              )}
              <MessageReader
                key={activeThread}
                anchor={
                  hits.find((h) => h.thread.id === activeThread)?.message_id ??
                  (folder === "favorites"
                    ? (chosen?.favorite_message_id ?? undefined)
                    : undefined)
                }
                inbox={id}
                thread={activeThread}
                subject={chosen?.subject}
                canRead={
                  canRead && !manualUnread.has(activeThread) && !readPending
                }
                readRevision={readerRevisions[activeThread] ?? 0}
                onReply={onReply}
                update={update}
                deny={deny}
              />
            </div>
          </section>
        )}
      </div>
    </FavoriteContext.Provider>
  );
}

function LoadError({
  error,
  retry,
}: {
  error?: APIError | null;
  retry: () => void;
}) {
  const t = useTranslations("Mail");
  return (
    <>
      <Feedback message={error} />
      <button className="secondary-button" onClick={retry}>
        {t("retry")}
      </button>
    </>
  );
}
